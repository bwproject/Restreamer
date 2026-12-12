package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/datarhei/core/v16/restream"
	"github.com/labstack/echo/v4"
	"github.com/lithammer/shortuuid/v4"
)

const destinationMetadataKey = "projectbw.destinations.v1"
const destinationMaxBody = 64 << 10

// Shared across HTTP and HTTPS server instances, which may serve the same registry.
var destinationRegistryMu sync.Mutex

// DestinationHandler manages output destination definitions. Stream keys are
// encrypted before they are written to the Restreamer metadata store and are
// never returned by the API.
type DestinationHandler struct {
	restream restream.Restreamer
	aead     cipher.AEAD
}

type destinationRecord struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Provider       string `json:"provider"`
	URL            string `json:"url"`
	TrackMode      string `json:"track_mode"`
	TrackID        uint32 `json:"track_id,omitempty"`
	EncryptedKey   string `json:"encrypted_key,omitempty"`
}

type destinationRequest struct {
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	URL           string `json:"url"`
	StreamKey     string `json:"stream_key"`
	TrackMode     string `json:"track_mode"`
	TrackID       uint32 `json:"track_id"`
	ClearStreamKey bool `json:"clear_stream_key"`
}

type destinationResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Provider     string `json:"provider"`
	URL          string `json:"url"`
	TrackMode    string `json:"track_mode"`
	TrackID      uint32 `json:"track_id,omitempty"`
	HasStreamKey bool   `json:"has_stream_key"`
}

// NewDestinations creates a destination manager. The encryption key should be
// a stable server secret; changing it makes previously stored stream keys unreadable.
func NewDestinations(r restream.Restreamer, encryptionSecret string) (*DestinationHandler, error) {
	if r == nil {
		return nil, errors.New("restreamer is required")
	}
	if strings.TrimSpace(encryptionSecret) == "" {
		return nil, errors.New("destination encryption secret is required")
	}
	keyHash := sha256.Sum256([]byte(encryptionSecret))
	block, err := aes.NewCipher(keyHash[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &DestinationHandler{restream: r, aead: aead}, nil
}

func (h *DestinationHandler) encrypt(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	nonce := make([]byte, h.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := h.aead.Seal(nonce, nonce, []byte(value), nil)
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (h *DestinationHandler) load() (map[string]destinationRecord, error) {
	data, err := h.restream.GetMetadata(destinationMetadataKey)
	if errors.Is(err, restream.ErrMetadataKeyNotFound) {
		return map[string]destinationRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	records := map[string]destinationRecord{}
	if err := json.Unmarshal(encoded, &records); err != nil {
		return nil, fmt.Errorf("decode destination registry: %w", err)
	}
	return records, nil
}

func (h *DestinationHandler) save(records map[string]destinationRecord) error {
	return h.restream.SetMetadata(destinationMetadataKey, records)
}

func (h *DestinationHandler) decodeKey(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	sealed, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil || len(sealed) < h.aead.NonceSize() {
		return "", errors.New("stored stream key is invalid")
	}
	nonce, ciphertext := sealed[:h.aead.NonceSize()], sealed[h.aead.NonceSize():]
	plain, err := h.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", errors.New("unable to decrypt stored stream key")
	}
	return string(plain), nil
}

func publicDestination(record destinationRecord) destinationResponse {
	return destinationResponse{
		ID: record.ID, Name: record.Name, Provider: record.Provider,
		URL: record.URL, TrackMode: record.TrackMode, TrackID: record.TrackID,
		HasStreamKey: record.EncryptedKey != "",
	}
}

func (h *DestinationHandler) bind(c echo.Context) (destinationRequest, error) {
	var input destinationRequest
	body := http.MaxBytesReader(c.Response(), c.Request().Body, destinationMaxBody)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return input, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return input, errors.New("request must contain one JSON object")
	}
	return input, nil
}

func validateDestination(input destinationRequest) error {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 80 {
		return errors.New("name is required and must be at most 80 characters")
	}
	switch input.Provider {
	case "twitch", "youtube", "rtmp", "rtmps":
	default:
		return errors.New("provider must be twitch, youtube, rtmp, or rtmps")
	}
	parsed, err := url.Parse(strings.TrimSpace(input.URL))
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return errors.New("url must be a valid RTMP/RTMPS URL without embedded credentials")
	}
	if parsed.Scheme != "rtmp" && parsed.Scheme != "rtmps" {
		return errors.New("url scheme must be rtmp or rtmps")
	}
	if strings.ContainsAny(input.URL, "\r\n") {
		return errors.New("url contains invalid characters")
	}
	if input.TrackMode == "" {
		input.TrackMode = "single"
	}
	if input.TrackMode != "single" && input.TrackMode != "multitrack" {
		return errors.New("track_mode must be single or multitrack")
	}
	if input.TrackMode == "multitrack" && input.Provider != "twitch" {
		return errors.New("multitrack mode is currently supported only for Twitch destinations")
	}
	if input.TrackMode == "single" && input.TrackID > 31 {
		return errors.New("track_id must be between 0 and 31")
	}
	return nil
}

// List returns configured destinations without exposing their stream keys.
func (h *DestinationHandler) List(c echo.Context) error {
	destinationRegistryMu.Lock()
	defer destinationRegistryMu.Unlock()
	records, err := h.load()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to load destinations")
	}
	result := make([]destinationResponse, 0, len(records))
	for _, record := range records {
		result = append(result, publicDestination(record))
	}
	return c.JSON(http.StatusOK, result)
}

// Create stores a destination definition. This endpoint configures routing
// metadata only; it does not start a relay or transcode a stream.
func (h *DestinationHandler) Create(c echo.Context) error {
	input, err := h.bind(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid destination JSON")
	}
	if err := validateDestination(input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if strings.TrimSpace(input.StreamKey) == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "stream_key is required")
	}
	encrypted, err := h.encrypt(input.StreamKey)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to protect stream key")
	}
	destinationRegistryMu.Lock()
	defer destinationRegistryMu.Unlock()
	records, err := h.load()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to load destinations")
	}
	id := shortuuid.New()
	record := destinationRecord{
		ID: id, Name: strings.TrimSpace(input.Name), Provider: input.Provider,
		URL: strings.TrimSpace(input.URL), TrackMode: input.TrackMode,
		TrackID: input.TrackID, EncryptedKey: encrypted,
	}
	if record.TrackMode == "" {
		record.TrackMode = "single"
	}
	records[id] = record
	if err := h.save(records); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to save destination")
	}
	return c.JSON(http.StatusCreated, publicDestination(record))
}

// Update replaces a destination definition. An empty stream_key preserves the
// existing key unless clear_stream_key is explicitly set.
func (h *DestinationHandler) Update(c echo.Context) error {
	input, err := h.bind(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid destination JSON")
	}
	if err := validateDestination(input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	destinationRegistryMu.Lock()
	defer destinationRegistryMu.Unlock()
	records, err := h.load()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to load destinations")
	}
	id := c.Param("id")
	record, ok := records[id]
	if !ok {
		return echo.NewHTTPError(http.StatusNotFound, "destination not found")
	}
	record.Name = strings.TrimSpace(input.Name)
	record.Provider = input.Provider
	record.URL = strings.TrimSpace(input.URL)
	record.TrackMode = input.TrackMode
	if record.TrackMode == "" {
		record.TrackMode = "single"
	}
	record.TrackID = input.TrackID
	if input.ClearStreamKey {
		record.EncryptedKey = ""
	} else if input.StreamKey != "" {
		record.EncryptedKey, err = h.encrypt(input.StreamKey)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "unable to protect stream key")
		}
	}
	records[id] = record
	if err := h.save(records); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to save destination")
	}
	return c.JSON(http.StatusOK, publicDestination(record))
}

// Delete removes a destination definition.
func (h *DestinationHandler) Delete(c echo.Context) error {
	destinationRegistryMu.Lock()
	defer destinationRegistryMu.Unlock()
	records, err := h.load()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to load destinations")
	}
	id := c.Param("id")
	if _, ok := records[id]; !ok {
		return echo.NewHTTPError(http.StatusNotFound, "destination not found")
	}
	delete(records, id)
	if err := h.save(records); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "unable to save destination")
	}
	return c.NoContent(http.StatusNoContent)
}

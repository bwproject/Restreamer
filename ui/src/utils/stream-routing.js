const isLocalNetworkAddress = (address, protocol) => {
	const escapedProtocol = protocol === 'rtmp' ? 'rtmps?' : 'srt';
	const localHost = '(?:localhost|127\\.0\\.0\\.1|\\[::1\\])';
	return new RegExp('^' + escapedProtocol + '://' + localHost + '(?::[0-9]+)?(?:/|\\?|$)', 'i').test(address);
};

/**
 * Detects when an ingest reads the same channel from this Core instance.
 * Such an input must not be published back to the same RTMP/SRT channel:
 * FFmpeg would create a second publisher and the tee output would fail.
 */
export function isInternalChannelInput(address, channelid, protocol) {
	if (typeof address !== 'string' || address.length === 0 || !channelid) {
		return false;
	}

	const streamName = protocol === 'rtmp' ? channelid + '.stream' : channelid;
	const isPlaceholder =
		protocol === 'rtmp'
			? address.includes('{rtmp,name=' + streamName + '}')
			: protocol === 'srt'
				? address.includes('{srt,name=' + channelid + ',mode=request}')
				: false;
	const isLocalURL = isLocalNetworkAddress(address, protocol);
	const referencesChannel = address.includes(streamName);
	const isIngestAddress = /(?:^|[/?&,])ingest(?:[/?&,]|$)/i.test(address);

	return (isPlaceholder || (isLocalURL && referencesChannel)) && !isIngestAddress;
}

export default isInternalChannelInput;

import * as Coders from '../../misc/coders/Encoders';
import * as M from '../../utils/metadata';

/**
 * createSourcesFromStreams creates a sources array with
 * one fake empty input and the given streams.
 * @param {array} streams
 * @returns
 */
export function createSourcesFromStreams(streams) {
	return [
		{
			type: 'network',
			inputs: [
				{
					address: '',
					options: [],
				},
			],
			streams: streams,
		},
	];
}

/**
 * createInputsOutputs creates the inputs and outputs based
 * on the sources, profiles, and outputs of the service.
 * the sources is constructed from the streams of the ingest.
 * the profiles are the encoding settings. the outputs from
 * the service only contain the output format options.
 *
 * @param {*} sources
 * @param {*} profiles encoding settings
 * @param {*} outputs service outputs (format options and address)
 * @returns
 */
export function createInputsOutputs(sources, profiles, outputs, requireVideo = true) {
	const [global, inpts, outpts] = M.createInputsOutputs(sources, profiles, requireVideo);

	if (inpts.length === 0 || outpts.length === 0) {
		return [global, [], []];
	}

	const out = [];
	const encodingOptions = Array.isArray(outpts[0].options) ? outpts[0].options : [];

	// Each destination keeps its own muxer and protocol options while sharing
	// the selected encoding profile. A missing options array is valid for a
	// destination that only needs an address.
	for (let i = 0; i < outputs.length; i++) {
		const output = outputs[i] || {};
		const destinationOptions = Array.isArray(output.options) ? output.options : [];

		out.push({
			address: output.address || '',
			options: [...encodingOptions, ...destinationOptions],
		});
	}

	return [global, inpts, out];
}

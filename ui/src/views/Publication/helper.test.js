import * as M from '../../utils/metadata';
import { createInputsOutputs } from './helper';

jest.mock('../../utils/metadata', () => ({
	createInputsOutputs: jest.fn(),
}));

describe('createInputsOutputs', () => {
	const globalOptions = ['-hide_banner'];
	const inputs = [{ address: 'rtmp://localhost/live', options: ['-iopt'] }];
	const encodedOutputs = [{ options: ['-map', '0:v', '-c:v', 'copy'] }];

	beforeEach(() => {
		jest.clearAllMocks();
		M.createInputsOutputs.mockReturnValue([globalOptions, inputs, encodedOutputs]);
	});

	test('preserves every destination and combines shared encoding with destination options', () => {
		const destinations = [
			{ address: 'rtmp://one.example/live/key', options: ['-f', 'flv'] },
			{ address: 'srt://two.example:9000?mode=caller', options: ['-f', 'mpegts'] },
		];

		const [global, actualInputs, outputs] = createInputsOutputs([], [], destinations);

		expect(global).toBe(globalOptions);
		expect(actualInputs).toBe(inputs);
		expect(outputs).toEqual([
			{ address: destinations[0].address, options: ['-map', '0:v', '-c:v', 'copy', '-f', 'flv'] },
			{ address: destinations[1].address, options: ['-map', '0:v', '-c:v', 'copy', '-f', 'mpegts'] },
		]);
		expect(destinations[0].options).toEqual(['-f', 'flv']);
	});

	test('allows destinations without a protocol options array', () => {
		const [, , outputs] = createInputsOutputs([], [], [{ address: 'udp://receiver.example:1234' }]);

		expect(outputs).toEqual([
			{ address: 'udp://receiver.example:1234', options: ['-map', '0:v', '-c:v', 'copy'] },
		]);
	});

	test('returns no outputs when no valid encoded input/output is available', () => {
		M.createInputsOutputs.mockReturnValue([globalOptions, [], encodedOutputs]);

		expect(createInputsOutputs([], [], [{ address: 'rtmp://one.example/live' }])).toEqual([globalOptions, [], []]);
	});
});

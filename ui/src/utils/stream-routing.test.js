import { isInternalChannelInput } from './stream-routing';

describe('isInternalChannelInput', () => {
	const channelid = '2e50aaa4-bb14-4751-bca2-0fc8c65fce9c';

	test.each([
		['RTMP Core placeholder', `{rtmp,name=${channelid}.stream}`, 'rtmp', true],
		['RTMP localhost URL', `rtmp://localhost:1935/rtmp/${channelid}.stream?token=secret`, 'rtmp', true],
		['RTMPS localhost URL', `rtmps://localhost:1936/rtmp/${channelid}.stream`, 'rtmp', true],
		['RTMP loopback IP URL', `rtmp://127.0.0.1:1935/rtmp/${channelid}.stream`, 'rtmp', true],
		['SRT Core placeholder', `{srt,name=${channelid},mode=request}`, 'srt', true],
		['SRT localhost URL', `srt://localhost:6000/?streamid=${channelid},mode:request`, 'srt', true],
		['different RTMP channel', 'rtmp://localhost:1935/rtmp/another.stream', 'rtmp', false],
		['remote RTMP channel', `rtmp://origin.example/rtmp/${channelid}.stream`, 'rtmp', false],
		['RTMP ingest URL', `rtmp://localhost:1935/ingest/${channelid}.stream`, 'rtmp', false],
		['empty address', '', 'rtmp', false],
		['missing address', null, 'rtmp', false],
	])('%s', (_name, address, protocol, expected) => {
		expect(isInternalChannelInput(address, channelid, protocol)).toBe(expected);
	});
});

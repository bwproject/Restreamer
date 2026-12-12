import SemverSatisfies from 'semver/functions/satisfies';
import { FFmpeg } from './version';

describe('FFmpeg compatibility', () => {
  test.each(['5.1.0', '5.1.6', '6.1.0', '6.1.2', '7.0.0', '7.1.1', '8.0.0', '8.1.1'])(
    'accepts FFmpeg %s',
    (version) => {
      expect(SemverSatisfies(version, FFmpeg)).toBe(true);
    }
  );

  test.each(['4.4.4', '5.0.0', '6.0.0', '7.0.0-beta1', '9.0.0'])(
    'rejects unsupported FFmpeg %s',
    (version) => {
      expect(SemverSatisfies(version, FFmpeg)).toBe(false);
    }
  );
});

import pkg from '../package.json';

const Core = '^16.11.0';
// Keep this range aligned with the FFmpeg versions shipped by ProjectBW Restreamer images.
const FFmpeg = '^5.1.0 || ^6.1.0 || ^7.0.0 || ^8.0.0';
const UI = pkg.bundle ? pkg.bundle : pkg.name + ' v' + pkg.version;
const Version = pkg.version;

export { Core, FFmpeg, UI, Version };

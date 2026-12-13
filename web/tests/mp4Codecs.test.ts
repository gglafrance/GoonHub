import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { readMp4Init } from '../app/utils/mp4Codecs';

// Init segments (ftyp + moov) of fragmented MP4 written by ffmpeg with the movflags of the
// conversion endpoint (frag_keyframe+empty_moov+default_base_moof)
const fixture = (name: string) =>
    new Uint8Array(readFileSync(join(import.meta.dir, 'fixtures', 'mp4-init', `${name}.init`)));

describe('readMp4Init', () => {
    test('H.264 High + AAC LC', () => {
        expect(readMp4Init(fixture('h264_aac'))).toEqual({
            complete: true,
            mime: 'video/mp4; codecs="avc1.64000d,mp4a.40.2"',
            codecs: ['avc1.64000d', 'mp4a.40.2'],
        });
    });

    test('H.264 Constrained Baseline + MP3', () => {
        const init = readMp4Init(fixture('h264_mp3'));
        expect(init.complete && init.mime).toBe('video/mp4; codecs="avc1.42c00d,mp4a.6b"');
    });

    test('HEVC Main and Main 10 (hvc1)', () => {
        const main = readMp4Init(fixture('hevc_aac'));
        expect(main.complete && main.mime).toBe('video/mp4; codecs="hvc1.1.6.L60.90,mp4a.40.2"');
        const main10 = readMp4Init(fixture('hevc10'));
        expect(main10.complete && main10.mime).toBe('video/mp4; codecs="hvc1.2.4.L60.90"');
    });

    test('VP9 + Opus', () => {
        const init = readMp4Init(fixture('vp9_opus'));
        expect(init.complete && init.codecs[0]).toMatch(/^vp09\.00\.\d\d\.08$/);
        expect(init.complete && init.codecs[1]).toBe('opus');
    });

    test('AV1 without audio', () => {
        const init = readMp4Init(fixture('av1'));
        expect(init.complete && init.mime).toBe('video/mp4; codecs="av01.0.00M.08"');
    });

    test('incomplete until the whole moov box is there', () => {
        const bytes = fixture('h264_aac');
        expect(readMp4Init(bytes.subarray(0, 4))).toEqual({ complete: false });
        expect(readMp4Init(bytes.subarray(0, 40))).toEqual({ complete: false });
        expect(readMp4Init(bytes.subarray(0, bytes.length - 1))).toEqual({ complete: false });
    });

    test('media data after the init segment is ignored', () => {
        const init = fixture('h264_aac');
        const withMedia = new Uint8Array(init.length + 16);
        withMedia.set(init);
        withMedia.set([0, 0, 0, 16, 0x6d, 0x6f, 0x6f, 0x66], init.length); // moof header
        const read = readMp4Init(withMedia);
        expect(read.complete && read.mime).toBe('video/mp4; codecs="avc1.64000d,mp4a.40.2"');
    });

    test('an unknown sample entry gives no MIME type', () => {
        const bytes = fixture('h264_aac').slice();
        const text = new TextDecoder('latin1').decode(bytes);
        const at = text.indexOf('avc1');
        bytes.set([0x78, 0x78, 0x78, 0x78], at); // "xxxx"
        const read = readMp4Init(bytes);
        expect(read.complete).toBe(true);
        expect(read.complete && read.mime).toBeNull();
    });
});

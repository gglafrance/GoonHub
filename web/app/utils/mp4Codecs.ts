// Reads the init segment (ftyp + moov) at the start of a fragmented MP4 stream and builds
// the MIME type with the codecs parameter that MediaSource.addSourceBuffer() needs
// (e.g. video/mp4; codecs="avc1.64001f,mp4a.40.2").

interface Box {
    type: string;
    // offset of the content (after the header) and end of the box, in the buffer
    start: number;
    end: number;
}

/** Init segment of the stream: incomplete (wait for more bytes) or read. */
export type Mp4Init =
    | { complete: false }
    | {
          complete: true;
          // MIME type for addSourceBuffer, null when a codec is unknown here
          mime: string | null;
          codecs: string[];
      };

// Larger than any real moov of a converted stream: past this, the stream is not an fMP4
export const MAX_INIT_SEGMENT_BYTES = 4 * 1024 * 1024;

const fourcc = (b: Uint8Array, at: number) =>
    String.fromCharCode(b[at]!, b[at + 1]!, b[at + 2]!, b[at + 3]!);

const u32 = (b: Uint8Array, at: number) =>
    ((b[at]! << 24) | (b[at + 1]! << 16) | (b[at + 2]! << 8) | b[at + 3]!) >>> 0;

const hex2 = (n: number) => n.toString(16).padStart(2, '0');
const dec2 = (n: number) => String(n).padStart(2, '0');

// Boxes found between from and to. A box running past the buffer is returned with
// end > to (incomplete).
function boxes(b: Uint8Array, from: number, to: number): Box[] {
    const out: Box[] = [];
    let at = from;
    while (at + 8 <= to) {
        let size = u32(b, at);
        const type = fourcc(b, at + 4);
        let header = 8;
        if (size === 1) {
            if (at + 16 > to) {
                out.push({ type, start: at + 16, end: Number.POSITIVE_INFINITY });
                break;
            }
            // 64-bit size: an init segment never needs the high word
            size = u32(b, at + 12) + u32(b, at + 8) * 2 ** 32;
            header = 16;
        } else if (size === 0) {
            size = to - at;
        }
        if (size < header) break;
        out.push({ type, start: at + header, end: at + size });
        at += size;
    }
    return out;
}

const child = (b: Uint8Array, parent: Box, type: string) =>
    boxes(b, parent.start, parent.end).find((x) => x.type === type);

function path(b: Uint8Array, parent: Box, types: string[]): Box | undefined {
    let box: Box | undefined = parent;
    for (const type of types) {
        if (!box) return undefined;
        box = child(b, box, type);
    }
    return box;
}

// Reverses the 32 bits of n (general_profile_compatibility_flags in the HEVC codec string)
function reverseBits32(n: number): number {
    let r = 0;
    for (let i = 0; i < 32; i++) {
        r = (r << 1) | ((n >>> i) & 1);
    }
    return r >>> 0;
}

function avcCodec(b: Uint8Array, type: string, avcC: Box | undefined): string | null {
    if (!avcC || avcC.end - avcC.start < 4) return null;
    const at = avcC.start;
    return `${type}.${hex2(b[at + 1]!)}${hex2(b[at + 2]!)}${hex2(b[at + 3]!)}`;
}

// ISO/IEC 14496-15 annex E: hvc1.<space><profile>.<compat>.<tier><level>[.<constraints>]
function hevcCodec(b: Uint8Array, type: string, hvcC: Box | undefined): string | null {
    if (!hvcC || hvcC.end - hvcC.start < 13) return null;
    const at = hvcC.start;
    const space = b[at + 1]! >> 6;
    const tier = (b[at + 1]! >> 5) & 1;
    const profile = b[at + 1]! & 0x1f;
    const compat = reverseBits32(u32(b, at + 2));
    const level = b[at + 12]!;
    const constraints: number[] = [];
    for (let i = 0; i < 6; i++) constraints.push(b[at + 6 + i]!);
    while (constraints.length && constraints[constraints.length - 1] === 0) constraints.pop();
    const prefix = ['', 'A', 'B', 'C'][space] ?? '';
    const parts = [
        type,
        `${prefix}${profile}`,
        compat.toString(16),
        `${tier ? 'H' : 'L'}${level}`,
        ...constraints.map((c) => c.toString(16)),
    ];
    return parts.join('.');
}

// vp09.<profile>.<level>.<bit depth>
function vp9Codec(b: Uint8Array, vpcC: Box | undefined): string | null {
    if (!vpcC || vpcC.end - vpcC.start < 7) return null;
    const at = vpcC.start + 4; // full box
    return `vp09.${dec2(b[at]!)}.${dec2(b[at + 1]!)}.${dec2(b[at + 2]! >> 4)}`;
}

// av01.<profile>.<level><tier>.<bit depth>
function av1Codec(b: Uint8Array, av1C: Box | undefined): string | null {
    if (!av1C || av1C.end - av1C.start < 3) return null;
    const at = av1C.start;
    const profile = b[at + 1]! >> 5;
    const level = b[at + 1]! & 0x1f;
    const tier = (b[at + 2]! >> 7) & 1;
    const high = (b[at + 2]! >> 6) & 1;
    const twelve = (b[at + 2]! >> 5) & 1;
    const depth = high ? (twelve ? 12 : 10) : 8;
    return `av01.${profile}.${dec2(level)}${tier ? 'H' : 'M'}.${dec2(depth)}`;
}

// Size field of an MPEG-4 descriptor (1 to 4 bytes of 7 bits)
function descriptorSize(b: Uint8Array, at: number, end: number): { size: number; next: number } {
    let size = 0;
    let i = at;
    for (let n = 0; n < 4 && i < end; n++) {
        const byte = b[i++]!;
        size = (size << 7) | (byte & 0x7f);
        if (!(byte & 0x80)) break;
    }
    return { size, next: i };
}

// mp4a.40.<audio object type> (AAC), mp4a.6b (MP3), from the esds box
function mp4aCodec(b: Uint8Array, esds: Box | undefined): string | null {
    if (!esds) return null;
    let at = esds.start + 4; // full box
    const end = esds.end;
    if (b[at] !== 0x03) return null;
    at = descriptorSize(b, at + 1, end).next;
    const flags = b[at + 2]!;
    at += 3;
    if (flags & 0x80) at += 2;
    if (flags & 0x40) at += 1 + b[at]!;
    if (flags & 0x20) at += 2;
    if (b[at] !== 0x04) return null;
    at = descriptorSize(b, at + 1, end).next;
    const oti = b[at]!;
    if (oti === 0x6b || oti === 0x69) return 'mp4a.6b';
    if (oti !== 0x40) return `mp4a.${hex2(oti)}`;
    at += 13;
    if (b[at] !== 0x05) return 'mp4a.40.2';
    at = descriptorSize(b, at + 1, end).next;
    let aot = b[at]! >> 3;
    if (aot === 31) aot = 32 + (((b[at]! & 0x07) << 3) | (b[at + 1]! >> 5));
    return `mp4a.40.${aot}`;
}

// Child boxes of a sample entry start after its fixed fields
function sampleEntryChildren(b: Uint8Array, entry: Box, handler: string): Box {
    if (handler === 'vide') return { ...entry, start: entry.start + 78 };
    // Audio: version 1 and 2 (QuickTime) entries have more fields
    const version = (b[entry.start + 8]! << 8) | b[entry.start + 9]!;
    const extra = version === 1 ? 16 : version === 2 ? 36 : 0;
    return { ...entry, start: entry.start + 28 + extra };
}

function trackCodec(b: Uint8Array, trak: Box): { handler: string; codec: string | null } | null {
    const mdia = child(b, trak, 'mdia');
    if (!mdia) return null;
    const hdlr = child(b, mdia, 'hdlr');
    const handler = hdlr && hdlr.end - hdlr.start >= 12 ? fourcc(b, hdlr.start + 8) : '';
    if (handler !== 'vide' && handler !== 'soun') return null;
    const stsd = path(b, mdia, ['minf', 'stbl', 'stsd']);
    if (!stsd) return { handler, codec: null };
    // full box + entry count, then the first sample entry
    const entry = boxes(b, stsd.start + 8, stsd.end)[0];
    if (!entry) return { handler, codec: null };
    const inner = sampleEntryChildren(b, entry, handler);
    const sub = (type: string) => child(b, inner, type);
    switch (entry.type) {
        case 'avc1':
        case 'avc3':
            return { handler, codec: avcCodec(b, entry.type, sub('avcC')) };
        case 'hvc1':
        case 'hev1':
            return { handler, codec: hevcCodec(b, entry.type, sub('hvcC')) };
        case 'vp09':
            return { handler, codec: vp9Codec(b, sub('vpcC')) };
        case 'av01':
            return { handler, codec: av1Codec(b, sub('av1C')) };
        case 'mp4a':
            return { handler, codec: mp4aCodec(b, sub('esds')) };
        case 'Opus':
            return { handler, codec: 'opus' };
        case 'fLaC':
            return { handler, codec: 'flac' };
        case 'ac-3':
        case 'ec-3':
            return { handler, codec: entry.type };
        default:
            return { handler, codec: null };
    }
}

/**
 * Reads the init segment at the start of bytes. Incomplete until the whole moov box is
 * there. The codecs come video first, then audio.
 */
export function readMp4Init(bytes: Uint8Array): Mp4Init {
    const top = boxes(bytes, 0, bytes.length);
    const moov = top.find((box) => box.type === 'moov');
    if (!moov || moov.end > bytes.length) return { complete: false };
    const tracks = boxes(bytes, moov.start, moov.end)
        .filter((box) => box.type === 'trak')
        .map((trak) => trackCodec(bytes, trak))
        .filter((t): t is { handler: string; codec: string | null } => !!t)
        .sort((a, b) => (a.handler === b.handler ? 0 : a.handler === 'vide' ? -1 : 1));
    const codecs = tracks.map((t) => t.codec);
    if (!codecs.length || codecs.some((c) => !c)) {
        return { complete: true, mime: null, codecs: codecs.filter((c): c is string => !!c) };
    }
    const list = codecs as string[];
    const hasVideo = tracks.some((t) => t.handler === 'vide');
    return {
        complete: true,
        mime: `${hasVideo ? 'video' : 'audio'}/mp4; codecs="${list.join(',')}"`,
        codecs: list,
    };
}

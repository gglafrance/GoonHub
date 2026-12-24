import { describe, expect, test } from 'bun:test';
import {
    ACTOR_METADATA_FIELDS,
    STUDIO_METADATA_FIELDS,
    formatMetadataValue,
    initialMetadataSelection,
    metadataUpdate,
    metadataValueChanged,
} from '../app/utils/metadataFields';

const details = {
    id: 'p1',
    name: 'New Name',
    aliases: ['A', 'B'],
    image: 'https://x/i.jpg',
    height: 180,
    hair_colour: 'Brown',
    birthplace: '',
    fake_boobs: false,
};

test('checked at first: what ThePornDB has and the actor lacks', () => {
    const actor = { name: 'Old', aliases: [], image_url: '', height_cm: null, fake_boobs: false };
    const selected = initialMetadataSelection(ACTOR_METADATA_FIELDS, details, actor);
    const checked = Object.keys(selected).filter((key) => selected[key]);
    expect(checked).toEqual(['aliases', 'image', 'height', 'hair_colour']);
    expect(Object.keys(selected)).toHaveLength(ACTOR_METADATA_FIELDS.length);
});

test('saved under the names of the actor, without the empty values', () => {
    const selected = { name: true, image: true, height: true, hair_colour: true, birthplace: true };
    expect(metadataUpdate(ACTOR_METADATA_FIELDS, details, selected)).toEqual({
        name: 'New Name',
        image_url: 'https://x/i.jpg',
        height_cm: 180,
        hair_color: 'Brown',
    });
    expect(metadataUpdate(ACTOR_METADATA_FIELDS, details, { fake_boobs: true })).toEqual({
        fake_boobs: false,
    });
    expect(metadataUpdate(STUDIO_METADATA_FIELDS, { logo: 'l' }, { logo: true })).toEqual({
        logo: 'l',
    });
});

test('changed: a value that differs from the current one', () => {
    expect(metadataValueChanged('a', 'b')).toBe(true);
    expect(metadataValueChanged('a', undefined)).toBe(true);
    expect(metadataValueChanged('a', 'a')).toBe(false);
    expect(metadataValueChanged('', 'b')).toBe(false);
    expect(metadataValueChanged(undefined, null)).toBe(false);
    expect(metadataValueChanged(false, true)).toBe(true);
    expect(metadataValueChanged(['a'], ['a'])).toBe(false);
    expect(metadataValueChanged(['b', 'a'], ['a', 'b'])).toBe(true);
    expect(metadataValueChanged(['a'], undefined)).toBe(true);
    expect(metadataValueChanged([], ['a'])).toBe(false);
    expect(metadataValueChanged(undefined, ['a'])).toBe(false);
});

describe('text of the values', () => {
    const formatDate = (value: string) => `<${value}>`;
    const text = (value: unknown, format?: Parameters<typeof formatMetadataValue>[1]) =>
        formatMetadataValue(value, format, formatDate);

    test('by format', () => {
        expect(text('x')).toBe('x');
        expect(text(1999)).toBe('1999');
        expect(text(['a', 'b'], 'list')).toBe('a, b');
        expect(text('1990-01-02', 'date')).toBe('<1990-01-02>');
        expect(text(180, 'cm')).toBe('180cm');
        expect(text(70, 'kg')).toBe('70kg');
        expect(text(true, 'yesNo')).toBe('Yes');
        expect(text(false, 'yesNo')).toBe('No');
        expect(text(4.5, 'number')).toBe('4.5');
    });

    test('"-" without value', () => {
        for (const value of [null, undefined, '']) expect(text(value, 'yesNo')).toBe('-');
        expect(text([], 'list')).toBe('-');
        expect(text(0, 'cm')).toBe('-');
        expect(text(0, 'number')).toBe('-');
    });
});

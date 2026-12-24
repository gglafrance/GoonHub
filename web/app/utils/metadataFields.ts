import type { Actor, CreateActorInput } from '~/types/actor';
import type { PornDBPerformerDetails, PornDBSiteDetails } from '~/types/porndb';
import type { Studio } from '~/types/studio';

/** How a value is shown in the comparison; without it, as text. */
export type MetadataFormat = 'list' | 'date' | 'cm' | 'kg' | 'yesNo' | 'number';

/** A field ThePornDB may fill: `key` in its details, `target` in the actor or studio. */
export interface MetadataField<Key = string, Target = string> {
    key: Key;
    target: Target;
    label: string;
    format?: MetadataFormat;
}

export const ACTOR_METADATA_FIELDS: MetadataField<keyof PornDBPerformerDetails, keyof Actor>[] = [
    { key: 'name', target: 'name', label: 'Name' },
    { key: 'aliases', target: 'aliases', label: 'Aliases', format: 'list' },
    { key: 'image', target: 'image_url', label: 'Image' },
    { key: 'gender', target: 'gender', label: 'Gender' },
    { key: 'birthday', target: 'birthday', label: 'Birthday', format: 'date' },
    { key: 'deathday', target: 'date_of_death', label: 'Date of Death', format: 'date' },
    { key: 'astrology', target: 'astrology', label: 'Astrology' },
    { key: 'birthplace', target: 'birthplace', label: 'Birthplace' },
    { key: 'ethnicity', target: 'ethnicity', label: 'Ethnicity' },
    { key: 'nationality', target: 'nationality', label: 'Nationality' },
    { key: 'career_start_year', target: 'career_start_year', label: 'Career Start' },
    { key: 'career_end_year', target: 'career_end_year', label: 'Career End' },
    { key: 'height', target: 'height_cm', label: 'Height', format: 'cm' },
    { key: 'weight', target: 'weight_kg', label: 'Weight', format: 'kg' },
    { key: 'measurements', target: 'measurements', label: 'Measurements' },
    { key: 'cupsize', target: 'cupsize', label: 'Cup Size' },
    { key: 'hair_colour', target: 'hair_color', label: 'Hair Color' },
    { key: 'eye_colour', target: 'eye_color', label: 'Eye Color' },
    { key: 'tattoos', target: 'tattoos', label: 'Tattoos' },
    { key: 'piercings', target: 'piercings', label: 'Piercings' },
    { key: 'fake_boobs', target: 'fake_boobs', label: 'Enhanced', format: 'yesNo' },
    { key: 'same_sex_only', target: 'same_sex_only', label: 'Same-sex Only', format: 'yesNo' },
];

export const STUDIO_METADATA_FIELDS: MetadataField<keyof PornDBSiteDetails, keyof Studio>[] = [
    { key: 'name', target: 'name', label: 'Name' },
    { key: 'short_name', target: 'short_name', label: 'Short Name' },
    { key: 'logo', target: 'logo', label: 'Logo' },
    { key: 'url', target: 'url', label: 'Website' },
    { key: 'description', target: 'description', label: 'Description' },
    { key: 'rating', target: 'rating', label: 'Rating', format: 'number' },
];

const isBlank = (value: unknown) => value === null || value === undefined || value === '';
const isEmpty = (value: unknown) => (Array.isArray(value) ? value.length === 0 : isBlank(value));

const valueOf = (values: object, key: string) => (values as Record<string, unknown>)[key];

/** The fields checked at first: those ThePornDB has and the entity lacks. */
export const initialMetadataSelection = (
    fields: readonly MetadataField[],
    details: object,
    current: object,
): Record<string, boolean> =>
    Object.fromEntries(
        fields.map(({ key, target }) => [
            key,
            !isEmpty(valueOf(details, key)) && isEmpty(valueOf(current, target)),
        ]),
    );

/** True when ThePornDB has a value (`next`) that differs from the current one. */
export const metadataValueChanged = (next: unknown, current: unknown): boolean => {
    if (Array.isArray(next) || Array.isArray(current)) {
        const a = (next as unknown[]) || [];
        const b = (current as unknown[]) || [];
        return a.length > 0 && (a.length !== b.length || a.some((v, i) => v !== b[i]));
    }
    return !isBlank(next) && next !== current;
};

/** What to save in the entity: the checked fields that have a value. */
export const metadataUpdate = (
    fields: readonly MetadataField[],
    details: object,
    selected: Record<string, boolean>,
): Record<string, unknown> => {
    const data: Record<string, unknown> = {};
    for (const { key, target } of fields) {
        const value = valueOf(details, key);
        if (selected[key] && !isBlank(value)) data[target] = value;
    }
    return data;
};

/** Text of a value in the comparison ("-" without value). */
export const formatMetadataValue = (
    value: unknown,
    format: MetadataFormat | undefined,
    formatDate: (value: string, options: { utc: boolean }) => string,
): string => {
    if (isBlank(value)) return '-';
    switch (format) {
        case 'list':
            return (value as string[]).join(', ') || '-';
        case 'date':
            return formatDate(value as string, { utc: true }) || '-';
        case 'cm':
        case 'kg':
            return value ? `${value}${format}` : '-';
        case 'yesNo':
            return value ? 'Yes' : 'No';
        case 'number':
            return value ? String(value) : '-';
        default:
            return String(value);
    }
};

/** The actor created from the details of a performer of ThePornDB (scene matching). */
export function actorInputFromPerformer(details: PornDBPerformerDetails): CreateActorInput {
    return {
        name: details.name,
        aliases: details.aliases,
        image_url: details.image,
        gender: details.gender,
        birthday: details.birthday,
        birthplace: details.birthplace,
        ethnicity: details.ethnicity,
        nationality: details.nationality,
        height_cm: details.height,
        weight_kg: details.weight,
        measurements: details.measurements,
        cupsize: details.cupsize,
        hair_color: details.hair_colour,
        eye_color: details.eye_colour,
        tattoos: details.tattoos,
        piercings: details.piercings,
        career_start_year: details.career_start_year,
        career_end_year: details.career_end_year,
        fake_boobs: details.fake_boobs,
        same_sex_only: details.same_sex_only,
    };
}

<script setup lang="ts">
import type { MosaicLimits } from '~/types/mosaic';
import type { SmartPlaylistLimits } from '~/types/playlist';

// Settings > General > Playback & limits (settings:manage): what applies to the whole server.
interface ServerSettings {
    serve_og_metadata: boolean;
    trash_retention_days: number;
    transcoding_enabled: boolean;
    // null: the default of the server configuration
    smart_playlist_max_items: number | null;
    mosaic_max_per_user: number | null;
    smart_playlist_limits?: SmartPlaylistLimits;
    mosaic_limits?: MosaicLimits;
}

const { getAppSettings, updateAppSettings } = useApiAdmin();

const complete = (data: Partial<ServerSettings>): ServerSettings => ({
    ...data,
    serve_og_metadata: data.serve_og_metadata ?? true,
    trash_retention_days: data.trash_retention_days ?? 7,
    transcoding_enabled: data.transcoding_enabled ?? true,
    smart_playlist_max_items: data.smart_playlist_max_items ?? null,
    mosaic_max_per_user: data.mosaic_max_per_user ?? null,
});

const { form, loadError } = useSettingsObject<ServerSettings>({
    load: async () => complete(await getAppSettings()),
    save: async (v) =>
        complete(
            (await updateAppSettings({
                serve_og_metadata: v.serve_og_metadata,
                trash_retention_days: v.trash_retention_days,
                transcoding_enabled: v.transcoding_enabled,
                smart_playlist_max_items: v.smart_playlist_max_items,
                mosaic_max_per_user: v.mosaic_max_per_user,
            })) ?? v,
        ),
});

const smart = computed(() => form.value?.smart_playlist_limits);
const mosaics = computed(() => form.value?.mosaic_limits);
const format = (n: number) => n.toLocaleString('en-US');

// The search never returns more results: a larger cap is cut there
const cutBySearch = computed(() => {
    const hits = smart.value?.search_max_hits ?? 0;
    const wanted = form.value?.smart_playlist_max_items ?? smart.value?.default ?? 0;
    return hits > 0 && wanted > hits ? hits : 0;
});
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
        <SettingsLoading v-else-if="!form" />
        <template v-else>
            <SettingsSection title="Playback">
                <SettingsSwitch
                    v-model="form.transcoding_enabled"
                    label="Convert videos while they play"
                    hint="For the formats browsers can't play (AVI, MKV, HEVC, WMV...). Uses the processor of the server. Off, these videos can only be downloaded."
                />
                <SettingsSwitch
                    v-model="form.serve_og_metadata"
                    label="Link previews"
                    hint="Discord and other sites show the title and picture of a shared link."
                />
            </SettingsSection>

            <!-- docs/SMART_PLAYLISTS.md, docs/MOSAIC.md -->
            <SettingsSection title="Limits" description="Left empty, the server default applies.">
                <SettingsNumber
                    v-model="form.smart_playlist_max_items"
                    label="Videos per smart playlist"
                    hint="Up to a few thousand, playlists open fast. Beyond that, their page gets slow."
                    nullable
                    :min="smart?.min ?? 1"
                    :max="smart?.max ?? 100000"
                    :placeholder="smart ? format(smart.default) : 'Default'"
                >
                    <template #hint>
                        <span v-if="cutBySearch" class="mt-0.5 block text-amber-300">
                            The search returns at most {{ format(cutBySearch) }} results (see the
                            Search tab): smart playlists stop there.
                        </span>
                    </template>
                </SettingsNumber>
                <SettingsNumber
                    v-model="form.mosaic_max_per_user"
                    label="Mosaics per account"
                    hint="0 for no limit."
                    nullable
                    :min="0"
                    :max="mosaics?.max ?? 100000"
                    :placeholder="
                        mosaics
                            ? mosaics.default === 0
                                ? 'No limit'
                                : format(mosaics.default)
                            : 'Default'
                    "
                />
            </SettingsSection>
        </template>

        <SettingsAppTranscodeCache />
    </div>
</template>

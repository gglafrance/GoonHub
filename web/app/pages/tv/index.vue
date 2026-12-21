<script setup lang="ts">
// TV channels (docs/TV_CHANNELS.md). While the TV is off there is nothing here but a word about
// it; an administrator gets the way to turn it on.
definePageMeta({ middleware: ['auth'], permissions: ['tv:watch'] });
useHead({ title: 'TV' });

const tv = useTvStore();
const perms = useMyPermissions();
const canSetUp = computed(() => perms.hasAny('tv:manage_channels', 'tv:manage_settings'));

// The header reads whether there is a TV (HeaderLiveSources); the channels are read while a page
// shows them
let unfollow: (() => void) | null = null;
onMounted(() => (unfollow = tv.follow()));
onBeforeUnmount(() => unfollow?.());
</script>

<template>
    <div class="mx-auto max-w-[120rem] px-4 pb-6 sm:px-5 sm:pt-4">
        <template v-if="tv.enabled && (tv.loaded || tv.channels.length)">
            <div v-if="tv.canPersonal || canSetUp" class="mb-2 hidden justify-end gap-4 sm:flex">
                <NuxtLink
                    v-if="tv.canPersonal"
                    to="/tv/channels"
                    class="text-dim text-xs hover:text-white"
                >
                    My channels
                </NuxtLink>
                <NuxtLink
                    v-if="canSetUp"
                    to="/settings?tab=tv"
                    class="text-dim text-xs hover:text-white"
                >
                    TV settings
                </NuxtLink>
            </div>
            <TvStation v-if="tv.channels.length" />
            <TvEmpty
                v-else
                title="No channel yet"
                :text="
                    canSetUp
                        ? 'Add one from a template, or make your own.'
                        : 'Channels show up here once there are some.'
                "
                :link="
                    canSetUp
                        ? { to: '/settings?tab=tv&subtab=channels', label: 'Add a channel' }
                        : tv.canPersonal
                          ? { to: '/tv/channels', label: 'Make a channel' }
                          : null
                "
            />
        </template>
        <TvEmpty v-else-if="tv.error" title="The TV could not be loaded" :text="tv.error" />
        <TvEmpty
            v-else-if="tv.status && !tv.enabled"
            title="The TV is turned off"
            text="This server has no TV channels at the moment."
            :link="canSetUp ? { to: '/settings?tab=tv', label: 'TV settings' } : null"
        />
        <div v-else class="flex justify-center py-24"><LoadingSpinner /></div>
    </div>
</template>

import videojs from 'video.js';

/**
 * The buttons added to the control bar of the player (components/ScenePlayer.vue). video.js keeps
 * the registered classes for good: declared in the component, the last ones registered kept the
 * whole page of a closed player in memory.
 */
type Player = ReturnType<typeof videojs>;

// Theater mode button interface for type safety
export interface TheaterModeButtonInstance {
    setTheaterMode: (active: boolean) => void;
    _onToggle: (() => void) | null;
}

// Scrubber toggle button interface for type safety
export interface ScrubberToggleButtonInstance {
    setActive: (active: boolean) => void;
    _onToggle: (() => void) | null;
}

// Playlist button interface for type safety
export interface PlaylistButtonInstance {
    setDisabled: (disabled: boolean) => void;
    _onClick: (() => void) | null;
}

// AB loop button interfaces for type safety
export interface ABLoopTimeButtonInstance {
    updateTime: (formatted: string) => void;
    setActive: (active: boolean) => void;
    _onLeftClick: (() => void) | null;
    _onRightClick: (() => void) | null;
}

export interface ABLoopToggleButtonInstance {
    setEnabled: (enabled: boolean) => void;
    _onToggle: (() => void) | null;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
const ButtonClass = videojs.getComponent('Button') as any;

if (ButtonClass) {
    class TheaterModeButton extends ButtonClass {
        private _theaterMode: boolean = false;
        public _onToggle: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._theaterMode = options?.theaterMode ?? false;
            this._onToggle = options?.onToggle ?? null;
            this.controlText(this._theaterMode ? 'Exit Theater Mode' : 'Theater Mode');
            this.updateIcon();
        }

        buildCSSClass() {
            return `vjs-theater-mode-control ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onToggle) {
                this._onToggle();
            }
        }

        setTheaterMode(active: boolean) {
            this._theaterMode = active;
            this.controlText(active ? 'Exit Theater Mode' : 'Theater Mode');
            this.updateIcon();
        }

        updateIcon() {
            const el = this.el();
            if (el) {
                el.innerHTML = this._theaterMode
                    ? `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="vjs-theater-icon"><path d="M8 3v3a2 2 0 0 1-2 2H3m18 0h-3a2 2 0 0 1-2-2V3m0 18v-3a2 2 0 0 1 2-2h3M3 16h3a2 2 0 0 1 2 2v3"/></svg>`
                    : `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="vjs-theater-icon"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></svg>`;
            }
        }
    }

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('TheaterModeButton', TheaterModeButton as any);

    // Shows or hides the thumbnail scrubber strip under the player (watch page)
    class ScrubberToggleButton extends ButtonClass {
        public _onToggle: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onToggle = options?.onToggle ?? null;
            this.setActive(options?.active ?? false);
            const el = this.el();
            if (el) {
                el.insertAdjacentHTML(
                    'beforeend',
                    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="vjs-scrubber-icon" aria-hidden="true"><rect x="2" y="7" width="20" height="10" rx="1.5"/><path d="M8.5 7v10M15.5 7v10M12 3v3M12 18v3"/></svg>`,
                );
            }
        }

        buildCSSClass() {
            return `vjs-scrubber-toggle-control ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onToggle) this._onToggle();
        }

        setActive(active: boolean) {
            this.controlText(active ? 'Hide Thumbnail Scrubber' : 'Show Thumbnail Scrubber');
            const el = this.el();
            if (el) el.classList.toggle('vjs-scrubber-toggle-active', active);
        }
    }

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('ScrubberToggleButton', ScrubberToggleButton as any);

    // Playlist previous button
    class PlaylistPrevButton extends ButtonClass {
        public _onClick: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onClick = options?.onClick ?? null;
            this.controlText('Previous');
            this.setIcon();
        }

        buildCSSClass() {
            return `vjs-playlist-prev-control ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onClick) this._onClick();
        }

        setDisabled(disabled: boolean) {
            const el = this.el();
            if (el) {
                if (disabled) {
                    el.classList.add('vjs-playlist-btn-disabled');
                } else {
                    el.classList.remove('vjs-playlist-btn-disabled');
                }
            }
        }

        setIcon() {
            const el = this.el();
            if (el) {
                el.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" class="vjs-playlist-icon"><path d="M9.195 18.44c1.25.714 2.805-.189 2.805-1.629v-2.34l6.945 3.968c1.25.715 2.805-.188 2.805-1.628V7.19c0-1.44-1.555-2.343-2.805-1.628L12 9.53v-2.34c0-1.44-1.555-2.343-2.805-1.628l-7.108 4.061c-1.26.72-1.26 2.536 0 3.256l7.108 4.061Z"/></svg>`;
            }
        }
    }

    // Playlist next button
    class PlaylistNextButton extends ButtonClass {
        public _onClick: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onClick = options?.onClick ?? null;
            this.controlText('Next');
            this.setIcon();
        }

        buildCSSClass() {
            return `vjs-playlist-next-control ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onClick) this._onClick();
        }

        setDisabled(disabled: boolean) {
            const el = this.el();
            if (el) {
                if (disabled) {
                    el.classList.add('vjs-playlist-btn-disabled');
                } else {
                    el.classList.remove('vjs-playlist-btn-disabled');
                }
            }
        }

        setIcon() {
            const el = this.el();
            if (el) {
                el.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" class="vjs-playlist-icon"><path d="M5.055 7.06C3.805 6.347 2.25 7.25 2.25 8.689v6.622c0 1.44 1.555 2.343 2.805 1.628L12 13.471v2.34c0 1.44 1.555 2.343 2.805 1.628l7.108-4.061c1.26-.72 1.26-2.536 0-3.256l-7.108-4.061C13.555 5.346 12 6.249 12 7.689v2.34L5.055 7.06Z"/></svg>`;
            }
        }
    }

    // AB Loop start time button: left-click sets start, right-click seeks to start
    class ABLoopStartButton extends ButtonClass {
        public _onLeftClick: (() => void) | null = null;
        public _onRightClick: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onLeftClick = options?.onLeftClick ?? null;
            this._onRightClick = options?.onRightClick ?? null;
            this.controlText('Loop Start: click to set, right-click to seek (or restart)');
            this.render();
            // Prevent context menu on right-click
            this.el().addEventListener('contextmenu', (e: Event) => {
                e.preventDefault();
                if (this._onRightClick) this._onRightClick();
            });
        }

        buildCSSClass() {
            return `vjs-ab-loop-time vjs-ab-loop-start ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onLeftClick) this._onLeftClick();
        }

        render() {
            const el = this.el();
            if (el)
                el.innerHTML = `<span class="vjs-ab-loop-label">A</span><span class="vjs-ab-loop-value">--:--</span>`;
        }

        updateTime(formatted: string) {
            const el = this.el();
            if (!el) return;
            const valueEl = el.querySelector('.vjs-ab-loop-value');
            if (valueEl) valueEl.textContent = formatted;
        }

        setActive(active: boolean) {
            const el = this.el();
            if (el) el.classList.toggle('vjs-ab-loop-time-active', active);
        }
    }

    // AB Loop end time button: left-click sets end, right-click seeks to end
    class ABLoopEndButton extends ButtonClass {
        public _onLeftClick: (() => void) | null = null;
        public _onRightClick: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onLeftClick = options?.onLeftClick ?? null;
            this._onRightClick = options?.onRightClick ?? null;
            this.controlText('Loop End: click to set, right-click to seek (or restart)');
            this.render();
            this.el().addEventListener('contextmenu', (e: Event) => {
                e.preventDefault();
                if (this._onRightClick) this._onRightClick();
            });
        }

        buildCSSClass() {
            return `vjs-ab-loop-time vjs-ab-loop-end ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onLeftClick) this._onLeftClick();
        }

        render() {
            const el = this.el();
            if (el)
                el.innerHTML = `<span class="vjs-ab-loop-label">B</span><span class="vjs-ab-loop-value">--:--</span>`;
        }

        updateTime(formatted: string) {
            const el = this.el();
            if (!el) return;
            const valueEl = el.querySelector('.vjs-ab-loop-value');
            if (valueEl) valueEl.textContent = formatted;
        }

        setActive(active: boolean) {
            const el = this.el();
            if (el) el.classList.toggle('vjs-ab-loop-time-active', active);
        }
    }

    // AB Loop toggle button: enables/disables looping
    class ABLoopToggleButton extends ButtonClass {
        private _enabled: boolean = false;
        public _onToggle: (() => void) | null = null;

        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        constructor(player: Player, options?: any) {
            super(player, options);
            this._onToggle = options?.onToggle ?? null;
            this.controlText('Toggle A/B Loop');
            this.updateIcon();
        }

        buildCSSClass() {
            return `vjs-ab-loop-toggle ${super.buildCSSClass()}`;
        }

        handleClick() {
            if (this._onToggle) this._onToggle();
        }

        setEnabled(enabled: boolean) {
            this._enabled = enabled;
            const el = this.el();
            if (el) el.classList.toggle('vjs-ab-loop-enabled', enabled);
            this.updateIcon();
        }

        updateIcon() {
            const el = this.el();
            if (!el) return;
            // Repeat/loop icon
            el.innerHTML = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="vjs-ab-loop-icon"><path d="M17 2l4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="M7 22l-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/></svg>`;
        }
    }

    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('PlaylistPrevButton', PlaylistPrevButton as any);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('PlaylistNextButton', PlaylistNextButton as any);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('ABLoopStartButton', ABLoopStartButton as any);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('ABLoopEndButton', ABLoopEndButton as any);
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    videojs.registerComponent('ABLoopToggleButton', ABLoopToggleButton as any);
}

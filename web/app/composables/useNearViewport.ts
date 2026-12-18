import type { InjectionKey, Ref } from 'vue';

interface NearViewportCallbacks {
    near: (near: boolean) => void;
    /** Width changes of the element, once a resize has settled. */
    width?: (width: number) => void;
}

export interface NearViewportObserver {
    observe: (el: Element, callbacks: NearViewportCallbacks) => void;
    unobserve: (el: Element) => void;
    /** Whether an element is near the viewport right now (forces a layout). */
    isNear: (el: Element) => boolean;
}

const NEAR_VIEWPORT_KEY: InjectionKey<NearViewportObserver> = Symbol('near-viewport');

// Width changes are reported once the resize stops (a window drag resizes on every frame)
const WIDTH_SETTLE_MS = 150;

/**
 * One IntersectionObserver (and one ResizeObserver) for the many cards of a long page: an element
 * is "near" when it is within `margin` viewport heights above or below the viewport. Provided by
 * the page, used by its cards (useNearViewport).
 */
export function provideNearViewport(margin = 1): NearViewportObserver {
    const callbacks = new Map<Element, NearViewportCallbacks>();
    let io: IntersectionObserver | null = null;
    if (typeof IntersectionObserver !== 'undefined') {
        io = new IntersectionObserver(
            (entries) => {
                for (const entry of entries) {
                    callbacks.get(entry.target)?.near(entry.isIntersecting);
                }
            },
            { rootMargin: `${margin * 100}% 0px` },
        );
    }

    const widths = new Map<Element, number>();
    let widthTimer: ReturnType<typeof setTimeout> | null = null;
    const flushWidths = () => {
        widthTimer = null;
        for (const [el, width] of widths) callbacks.get(el)?.width?.(width);
        widths.clear();
    };
    let ro: ResizeObserver | null = null;
    if (typeof ResizeObserver !== 'undefined') {
        ro = new ResizeObserver((entries) => {
            for (const entry of entries) widths.set(entry.target, entry.contentRect.width);
            if (widthTimer) clearTimeout(widthTimer);
            widthTimer = setTimeout(flushWidths, WIDTH_SETTLE_MS);
        });
    }

    const observer: NearViewportObserver = {
        observe(el, cbs) {
            callbacks.set(el, cbs);
            io?.observe(el);
            if (cbs.width) ro?.observe(el);
        },
        unobserve(el) {
            callbacks.delete(el);
            widths.delete(el);
            io?.unobserve(el);
            ro?.unobserve(el);
        },
        isNear(el) {
            if (!io) return true;
            const rect = el.getBoundingClientRect();
            const range = window.innerHeight * margin;
            return rect.bottom >= -range && rect.top <= window.innerHeight + range;
        },
    };

    onBeforeUnmount(() => {
        io?.disconnect();
        ro?.disconnect();
        if (widthTimer) clearTimeout(widthTimer);
        callbacks.clear();
        widths.clear();
    });

    provide(NEAR_VIEWPORT_KEY, observer);
    return observer;
}

/**
 * Whether `el` is near the viewport (see provideNearViewport): false until the element is
 * mounted, then kept up to date. Without a provider, always true. `onWidth` gets the width
 * changes of the element (after a resize settles).
 */
export function useNearViewport(
    el: Ref<HTMLElement | null>,
    onWidth?: (width: number) => void,
): Ref<boolean> {
    const observer = inject(NEAR_VIEWPORT_KEY, null);
    const near = ref(!observer);
    if (!observer) return near;

    onMounted(() => {
        if (!el.value) return;
        near.value = observer.isNear(el.value);
        observer.observe(el.value, {
            near: (value) => {
                near.value = value;
            },
            width: onWidth,
        });
    });
    onBeforeUnmount(() => {
        if (el.value) observer.unobserve(el.value);
    });
    return near;
}

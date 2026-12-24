interface AnchoredDropdownOptions {
    visible: () => boolean;
    /** Element the dropdown opens under; a click on it is not a click outside. */
    anchor: () => HTMLElement | null;
    /** Called on a click outside of the dropdown and of its anchor. */
    close: () => void;
    onOpen?: () => void;
    onClosed?: () => void;
}

/**
 * Fixed dropdown under an element (teleported to the body): follows it on scroll and closes on a
 * click outside. Bind `dropdownRef` and `dropdownStyle` to the dropdown element.
 */
export const useAnchoredDropdown = (options: AnchoredDropdownOptions) => {
    const dropdownRef = ref<HTMLElement | null>(null);
    const dropdownStyle = ref<{ top: string; left: string }>({ top: '0px', left: '0px' });
    let clickTimeout: ReturnType<typeof setTimeout> | null = null;

    const updatePosition = () => {
        const rect = options.anchor()?.getBoundingClientRect();
        if (!rect) return;
        dropdownStyle.value = { top: `${rect.bottom + 6}px`, left: `${rect.left}px` };
    };

    const onClickOutside = (event: MouseEvent) => {
        const target = event.target as Node;
        const anchor = options.anchor();
        if (
            dropdownRef.value &&
            !dropdownRef.value.contains(target) &&
            anchor &&
            !anchor.contains(target)
        ) {
            options.close();
        }
    };

    const stop = () => {
        if (clickTimeout) {
            clearTimeout(clickTimeout);
            clickTimeout = null;
        }
        document.removeEventListener('click', onClickOutside);
        window.removeEventListener('scroll', updatePosition, true);
    };

    watch(options.visible, (open) => {
        if (open) {
            updatePosition();
            options.onOpen?.();
            // Not the click that opens it
            clickTimeout = setTimeout(() => document.addEventListener('click', onClickOutside), 0);
            window.addEventListener('scroll', updatePosition, true);
        } else {
            stop();
            options.onClosed?.();
        }
    });

    onBeforeUnmount(stop);

    return { dropdownRef, dropdownStyle };
};

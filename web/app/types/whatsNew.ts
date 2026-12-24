// What's new window, page and announcements (contract: docs/WHATS_NEW.md).

export type WhatsNewCategory = 'new' | 'improved' | 'fixed';

/** A changelog entry as the signed-in user sees it. */
export interface WhatsNewEntry {
    id: string;
    category: WhatsNewCategory;
    title: string;
    /** Heroicons name of the entry (the category icon without it) */
    icon?: string;
    /** Short text with the small markdown subset of utils/miniMarkdown.ts */
    description: string;
    /** App path opened by the entry's button */
    link?: string;
    link_label?: string;
    unread: boolean;
}

/** A release (entries shipped together), newest first. */
export interface WhatsNewRelease {
    id: string;
    /** YYYY-MM-DD */
    date: string;
    title: string;
    /** Written after the fact: listed on the page, never unread */
    history: boolean;
    entries: WhatsNewEntry[];
}

/** An announcement published by a user holding announcements:publish. */
export interface Announcement {
    id: number;
    /** Read key ("announcement:<id>") */
    key: string;
    title: string;
    /** Markdown subset, rendered escaped */
    body: string;
    /** Author's username ('' when the account is gone) */
    author: string;
    created_at: string;
    updated_at: string;
    unread: boolean;
    can_edit: boolean;
}

/** GET /api/v1/whats-new/status */
export interface WhatsNewStatus {
    unread: number;
    auto_open: boolean;
}

/** GET /api/v1/whats-new */
export interface WhatsNewView extends WhatsNewStatus {
    releases: WhatsNewRelease[];
    announcements: Announcement[];
}

export interface AnnouncementInput {
    title: string;
    body: string;
}

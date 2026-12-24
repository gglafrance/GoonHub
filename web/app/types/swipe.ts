// Swipe Match API shapes (contract: docs/SWIPE_MATCH.md). Nothing here ever tells what another
// participant voted: only how many cards they went through, and the matches.
import type { SavedSearchFilters } from '~/types/saved_search';

export type SwipeVote = 'no' | 'yes' | 'super';
export type SwipeRule = 'all' | 'majority';
export type SwipeSourceKind = 'mix' | 'unwatched' | 'library' | 'search' | 'playlist';
export type SwipeEndReason = 'ended' | 'expired' | 'alone';

export interface SwipeUser {
    id: number;
    username: string;
    display_name: string;
    avatar_version: number;
}

export interface SwipeParticipant extends SwipeUser {
    status: 'invited' | 'joined';
    is_creator: boolean;
    voted: number;
}

export type SwipeInviteBlocker = 'member' | 'not_friend' | 'privacy' | 'permission';

export interface SwipeCandidate extends SwipeUser {
    friend: boolean;
    can_invite: boolean;
    reason?: SwipeInviteBlocker;
}

export interface SwipeSource {
    kind: SwipeSourceKind;
    // Only told to the creator
    label?: string;
    min_duration?: number;
    max_duration?: number;
}

export interface SwipeRoom {
    lobby_id: string;
    name: string;
    online_count: number;
    is_member: boolean;
    joinable: boolean;
}

export interface SwipeSession {
    id: string;
    name: string;
    rule: SwipeRule;
    source: SwipeSource;
    running: boolean;
    end_reason?: SwipeEndReason;
    created_at: string;
    expires_at: string;
    ended_at: string | null;
    is_creator: boolean;
    joined: boolean;
    creator: SwipeUser;
    participants: SwipeParticipant[];
    cards: number;
    voted: number;
    matches: number;
    room: SwipeRoom | null;
}

export interface SwipeCard {
    id: number;
    title: string;
    duration: number;
    width: number;
    height: number;
    thumbnail_url?: string;
    preview_url?: string;
    studio?: string;
    actors: string[];
    tags: string[];
}

export interface SwipeLastVote {
    scene_id: number;
    vote: SwipeVote;
    undoable: boolean;
}

export interface SwipeDeck {
    cards: SwipeCard[];
    remaining: number;
    voted: number;
    total: number;
    last_vote: SwipeLastVote | null;
}

export interface SwipeVoteResult {
    changed: boolean;
    match: SwipeCard | null;
    matches: number;
    voted: number;
    total: number;
}

export interface SwipeUndoResult {
    undone: boolean;
    card: SwipeCard | null;
    voted: number;
    total: number;
}

export interface SwipeMatch {
    scene: SwipeCard;
    matched_at: string;
    super: boolean;
    my_vote: SwipeVote | '';
}

export interface SwipeRoomResult {
    lobby_id: string;
    queued: number;
    suggested: number;
}

export interface SwipeConfig {
    enabled: boolean;
    max_participants: number;
    max_deck_size: number;
    default_deck_size: number;
    default_min_duration: number;
    session_lifetime_hours: number;
    max_active_sessions: number;
    // Goon2gether can be used: "Watch together" can be offered
    together: boolean;
}

export interface SwipeSummary {
    enabled: boolean;
    invitations: number;
}

export interface SwipeCreateBody {
    name: string;
    rule: SwipeRule;
    participant_ids: number[];
    source: {
        kind: SwipeSourceKind;
        filters?: SavedSearchFilters;
        saved_search_uuid?: string;
        playlist_uuid?: string;
        min_duration?: number;
        max_duration?: number;
    };
    deck_size: number;
    send_message: boolean;
}

export interface SwipeSettings {
    enabled: boolean;
    max_participants: number;
    max_deck_size: number;
    default_deck_size: number;
    default_min_duration: number;
    session_lifetime_hours: number;
    max_active_sessions: number;
    retention_days: number;
}

// SSE payloads (targeted at the participants)
export interface SwipeInvitedEvent {
    session_id: string;
    name: string;
    creator: SwipeUser;
    // A message with the invitation was sent too: it has its own toast
    message_sent: boolean;
}

export interface SwipeMatchEvent {
    session_id: string;
    name: string;
    scene: SwipeCard;
    matches: number;
}

export interface SwipeProgressEvent {
    session_id: string;
    user_id: number;
    voted: number;
    total: number;
}

export interface SwipeSessionEvent {
    session_id: string;
    what: 'participants' | 'extended' | 'ended' | 'deleted' | 'room';
}

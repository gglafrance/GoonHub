/**
 * Requests of the app start, sent by an inline script of the HTML page while the JS files are
 * still downloading: the session check, the settings and the permissions, which the auth
 * middleware waits for before it renders a page. The middleware takes their answers instead of
 * sending the same requests once the app runs.
 */
export interface BootRequests {
    me: Promise<Response>;
    settings: Promise<Response>;
    permissions: Promise<Response>;
}

/**
 * The inline script (nuxt.config.ts, in the head). Sends nothing when the middleware would not:
 * nobody signed in on this browser (persisted auth store), or a page without the auth middleware
 * (/login, /share, /invite). Kept dependency free; on any error the middleware sends the requests.
 */
export const BOOT_REQUESTS_SCRIPT =
    '(function(){try{if(/^\\/(login|share|invite)(\\/|$)/.test(location.pathname))return;' +
    "var a=JSON.parse(localStorage.getItem('auth-store')||'null');if(!a||!a.user)return;" +
    "var g=function(u){var r=fetch('/api/v1/'+u,{credentials:'include'});" +
    'r.catch(function(){});return r;};' +
    "window.__goonhubBoot={me:g('auth/me'),settings:g('settings')," +
    "permissions:g('auth/permissions')};}catch(e){}})();";

/** The requests sent by the inline script, once: null afterwards or when it sent none. */
export function takeBootRequests(): BootRequests | null {
    const holder = globalThis as { __goonhubBoot?: BootRequests };
    const sent = holder.__goonhubBoot ?? null;
    delete holder.__goonhubBoot;
    return sent;
}

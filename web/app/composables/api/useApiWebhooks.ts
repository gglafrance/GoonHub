import type {
    DiscordPayload,
    Webhook,
    WebhookDelivery,
    WebhookImageMode,
    WebhookInput,
    WebhookListResponse,
    WebhookTestResult,
} from '~/types/webhooks';

/** Discord webhooks admin API (docs/WEBHOOKS.md). */
export const useApiWebhooks = () => {
    const api = useApiCore();

    const call = <T>(path: string, method = 'GET', body?: unknown) =>
        api.send<T>(method, `/api/v1/admin/webhooks${path}`, body);

    return {
        fetchWebhooks: () => call<WebhookListResponse>(''),
        createWebhook: (input: WebhookInput) => call<Webhook>('', 'POST', input),
        updateWebhook: (id: number, input: WebhookInput) => call<Webhook>(`/${id}`, 'PUT', input),
        deleteWebhook: (id: number) => call<{ deleted: boolean }>(`/${id}`, 'DELETE'),
        testWebhook: (id: number) => call<WebhookTestResult>(`/${id}/test`, 'POST'),
        fetchDeliveries: (id: number) =>
            call<{ deliveries: WebhookDelivery[] }>(`/${id}/deliveries`),
        previewWebhook: (input: {
            event_type: string;
            mention: string;
            username: string;
            avatar_url: string;
            image_mode: WebhookImageMode;
        }) => call<DiscordPayload>('/preview', 'POST', input),
    };
};

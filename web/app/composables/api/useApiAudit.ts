import type { AuditEntry, AuditFacets, AuditListResponse } from '~/types/audit';

/** Audit log API (docs/AUDIT_LOG.md): list, one entry, facets. The CSV export is a link. */
export const useApiAudit = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    const fetchAuditLog = async (
        params: Record<string, string>,
        page: number,
        limit: number,
    ): Promise<AuditListResponse> => {
        const qs = new URLSearchParams({ ...params, page: String(page), limit: String(limit) });
        const response = await fetch(`/api/v1/audit?${qs}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchAuditEntry = async (id: number): Promise<AuditEntry> => {
        const response = await fetch(`/api/v1/audit/${id}`, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    const fetchAuditFacets = async (): Promise<AuditFacets> => {
        const response = await fetch('/api/v1/audit/facets', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    return { fetchAuditLog, fetchAuditEntry, fetchAuditFacets };
};

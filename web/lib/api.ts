import type {
    Draft, FounderDetail, Match, OutreachDetail, OutreachItem,
    Profile, ProfileFacts, TestSendResult,
} from './types';

const API_URL = (process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '');

export class ApiError extends Error {
    constructor(public status: number, public code: string, message: string) {
        super(message);
        this.name = 'ApiError';
    }
}

async function handle<T>(res: Response): Promise<T> {
    if (!res.ok) {
        let code = 'internal';
        let message = res.statusText || `HTTP ${res.status}`;
        try {
            const body = await res.json();
            code = body.code || code;
            message = body.message || message;
        } catch { /* non-JSON body */ }
        throw new ApiError(res.status, code, message);
    }
    if (res.status === 204) return undefined as T;
    return res.json() as Promise<T>;
}

export const api = {
    createProfileFromFile: async (file: File): Promise<Profile> => {
        const form = new FormData();
        form.append('file', file);
        const res = await fetch(`${API_URL}/profiles`, { method: 'POST', body: form });
        return handle<Profile>(res);
    },

    createProfileFromFacts: async (facts: Partial<ProfileFacts>): Promise<Profile> => {
        const res = await fetch(`${API_URL}/profiles`, {
            method: 'POST',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ facts }),
        });
        return handle<Profile>(res);
    },

    getProfile: async (id: string): Promise<Profile> => {
        const res = await fetch(`${API_URL}/profiles/${id}`, { cache: 'no-store' });
        return handle<Profile>(res);
    },

    updateProfile: async (id: string, facts: ProfileFacts): Promise<Profile> => {
        const res = await fetch(`${API_URL}/profiles/${id}`, {
            method: 'PUT',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ facts }),
        });
        return handle<Profile>(res);
    },

    confirmProfile: async (id: string): Promise<Profile> => {
        const res = await fetch(`${API_URL}/profiles/${id}/confirm`, { method: 'POST' });
        return handle<Profile>(res);
    },

    listMatches: async (profileId: string): Promise<{ items: Match[] }> => {
        const res = await fetch(`${API_URL}/profiles/${profileId}/matches`, { cache: 'no-store' });
        return handle<{ items: Match[] }>(res);
    },

    runMatching: async (profileId: string, limit = 10): Promise<{ items: Match[] }> => {
        const res = await fetch(`${API_URL}/profiles/${profileId}/matches`, {
            method: 'POST',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ limit }),
        });
        return handle<{ items: Match[] }>(res);
    },

    getFounder: async (id: number): Promise<FounderDetail> => {
        const res = await fetch(`${API_URL}/founders/${id}`, { cache: 'no-store' });
        return handle<FounderDetail>(res);
    },

    getDraft: async (matchId: string): Promise<Draft> => {
        const res = await fetch(`${API_URL}/matches/${matchId}/draft`, { cache: 'no-store' });
        return handle<Draft>(res);
    },

    createDraft: async (matchId: string, projectIndex?: number, force = false): Promise<Draft> => {
        const init: RequestInit = { method: 'POST' };
        if (projectIndex !== undefined) {
            init.headers = { 'content-type': 'application/json' };
            init.body = JSON.stringify({ project_index: projectIndex });
        }
        const res = await fetch(
            `${API_URL}/matches/${matchId}/draft${force ? '?force=true' : ''}`,
            init,
        );
        return handle<Draft>(res);
    },

    updateDraft: async (draftId: string, subject: string, editedBody: string): Promise<Draft> => {
        const res = await fetch(`${API_URL}/drafts/${draftId}`, {
            method: 'PUT',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ subject, edited_body: editedBody }),
        });
        return handle<Draft>(res);
    },

    testSend: async (draftId: string): Promise<TestSendResult> => {
        const res = await fetch(`${API_URL}/drafts/${draftId}/test-send`, { method: 'POST' });
        return handle<TestSendResult>(res);
    },

    listOutreach: async (profileId: string): Promise<{ items: OutreachItem[] }> => {
        const res = await fetch(`${API_URL}/outreach?profile_id=${profileId}`, { cache: 'no-store' });
        return handle<{ items: OutreachItem[] }>(res);
    },

    updateOutreach: async (id: string, patch: { status?: string; notes?: string }): Promise<OutreachDetail> => {
        const res = await fetch(`${API_URL}/outreach/${id}`, {
            method: 'PATCH',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify(patch),
        });
        return handle<OutreachDetail>(res);
    },
};
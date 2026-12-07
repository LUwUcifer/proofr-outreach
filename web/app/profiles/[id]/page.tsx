'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner } from '@/components/ui';
import type { Profile, ProfileFacts } from '@/lib/types';

export default function ProfilePage({ params }: { params: { id: string } }) {
    const { id } = params;
    const router = useRouter();
    const [profile, setProfile] = useState<Profile | null>(null);
    const [facts, setFacts] = useState<ProfileFacts | null>(null);
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [confirming, setConfirming] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [success, setSuccess] = useState<string | null>(null);

    useEffect(() => {
        api.getProfile(id)
            .then(p => { setProfile(p); setFacts(p.facts); })
            .catch(e => setError(e instanceof ApiError ? e.message : String(e)))
            .finally(() => setLoading(false));
    }, [id]);

    async function onSave() {
        if (!facts) return;
        setSaving(true); setError(null); setSuccess(null);
        try {
            const p = await api.updateProfile(id, facts);
            setProfile(p); setFacts(p.facts);
            setSuccess('Saved. Confirm when ready to match.');
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setSaving(false); }
    }

    async function onConfirm() {
        setConfirming(true); setError(null);
        try {
            await api.confirmProfile(id);
            router.push(`/profiles/${id}/matches`);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
            setConfirming(false);
        }
    }

    if (loading) return <div className="mx-auto max-w-3xl px-4 py-16"><Spinner label="Loading profile…" /></div>;
    if (!profile || !facts) return <div className="mx-auto max-w-3xl px-4 py-16"><Alert>{error || 'Profile not found'}</Alert></div>;

    return (
        <div className="min-h-[calc(100vh-56px)] bg-trello-bg">
            <div className="mx-auto max-w-3xl px-4 py-8">
                <div className="mb-6 flex items-center justify-between">
                    <div>
                        <h1 className="text-2xl font-bold text-trello-navy">Your background</h1>
                        <p className="mt-1 text-sm text-trello-gray">Fix anything the parser missed. Confirm to find matches.</p>
                    </div>
                    {profile.confirmed_at && (
                        <span className="rounded bg-trello-green/15 px-2 py-1 text-xs font-medium text-trello-green-hover">Confirmed</span>
                    )}
                </div>

                {profile.parse_warnings && profile.parse_warnings.length > 0 && (
                    <div className="mb-4">
                        <Alert variant="info">
                            <p className="font-medium">Some fields need your attention:</p>
                            <ul className="ml-4 mt-1 list-disc text-xs">
                                {profile.parse_warnings.map((w, i) => <li key={i}>{w}</li>)}
                            </ul>
                        </Alert>
                    </div>
                )}
                {error && <div className="mb-4"><Alert>{error}</Alert></div>}
                {success && <div className="mb-4"><Alert variant="success">{success}</Alert></div>}

                <div className="space-y-4 rounded-xl bg-white p-6 shadow-card">
                    <div className="grid gap-3 sm:grid-cols-2">
                        <Field label="Name" value={facts.name} onChange={v => setFacts({ ...facts, name: v })} required />
                        <Field label="College" value={facts.college} onChange={v => setFacts({ ...facts, college: v })} required />
                        <Field label="Degree" value={facts.degree} onChange={v => setFacts({ ...facts, degree: v })} />
                        <Field label="City" value={facts.city || ''} onChange={v => setFacts({ ...facts, city: v })} />
                        <Field label="Graduation year" value={String(facts.grad_year || '')} onChange={v => setFacts({ ...facts, grad_year: parseInt(v) || 0 })} numeric />
                    </div>

                    <ListField label="Skills" values={facts.skills} onChange={v => setFacts({ ...facts, skills: v })} />
                    <ListField label="Past companies" values={facts.companies} onChange={v => setFacts({ ...facts, companies: v })} />
                    <ListField label="Positions" values={facts.positions} onChange={v => setFacts({ ...facts, positions: v })} />
                    <ListField label="Interests" values={facts.interests} onChange={v => setFacts({ ...facts, interests: v })} />
                    <ListField label="Achievements" values={facts.achievements} onChange={v => setFacts({ ...facts, achievements: v })} />

                    <div className="flex flex-wrap gap-2 border-t border-trello-bg pt-4">
                        <Button onClick={onSave} disabled={saving} variant="secondary">
                            {saving ? <Spinner label="Saving…" /> : 'Save edits'}
                        </Button>
                        <Button onClick={onConfirm} disabled={confirming || !facts.name || !facts.college}>
                            {confirming ? <Spinner label="Confirming…" /> : 'Confirm & find matches'}
                        </Button>
                    </div>
                </div>
            </div>
        </div>
    );
}

function Field({ label, value, onChange, required, numeric }: {
    label: string; value: string; onChange: (v: string) => void; required?: boolean; numeric?: boolean;
}) {
    return (
        <label className="block">
            <span className="mb-1 block text-xs font-medium text-trello-gray">{label}{required && ' *'}</span>
            <input
                type={numeric ? 'number' : 'text'}
                value={value}
                onChange={e => onChange(e.target.value)}
                required={required}
                className="block w-full rounded border border-trello-bg-hover-2 px-3 py-2 text-sm focus:border-trello-blue"
            />
        </label>
    );
}

function ListField({ label, values, onChange }: { label: string; values: string[]; onChange: (v: string[]) => void }) {
    return (
        <label className="block">
            <span className="mb-1 block text-xs font-medium text-trello-gray">{label} (comma separated)</span>
            <input
                type="text"
                value={values.join(', ')}
                onChange={e => onChange(e.target.value.split(',').map(x => x.trim()).filter(Boolean))}
                className="block w-full rounded border border-trello-bg-hover-2 px-3 py-2 text-sm focus:border-trello-blue"
            />
        </label>
    );
}
'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner, Card, Field, Input, Badge, Skeleton } from '@/components/ui';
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

    if (loading) {
        return (
            <div className="min-h-[calc(100vh-56px)] bg-ink-50">
                <div className="mx-auto max-w-3xl px-4 py-10">
                    <Skeleton className="h-8 w-48 mb-3" />
                    <Skeleton className="h-4 w-96 mb-8" />
                    <Card className="p-6 space-y-4">
                        <div className="grid gap-4 sm:grid-cols-2">
                            {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-12 w-full" />)}
                        </div>
                    </Card>
                </div>
            </div>
        );
    }
    if (!profile || !facts) return <div className="mx-auto max-w-3xl px-4 py-16"><Alert>{error || 'Profile not found'}</Alert></div>;

    return (
        <div className="min-h-[calc(100vh-56px)] bg-ink-50">
            <div className="mx-auto max-w-3xl px-4 py-10">
                <div className="animate-fade-in-up mb-8 flex flex-wrap items-start justify-between gap-4">
                    <div>
                        <h1 className="text-2xl font-bold text-ink-900">Your background</h1>
                        <p className="mt-1 text-sm text-ink-500">
                            Fix anything the parser missed. Confirm to find matches.
                        </p>
                    </div>
                    {profile.confirmed_at && <Badge tone="success">✓ Confirmed</Badge>}
                </div>

                {profile.parse_warnings && profile.parse_warnings.length > 0 && (
                    <div className="mb-5">
                        <Alert variant="info">
                            <p className="font-medium">Some fields need your attention</p>
                            <ul className="mt-1 ml-4 list-disc space-y-0.5 text-xs opacity-90">
                                {profile.parse_warnings.map((w, i) => <li key={i}>{w}</li>)}
                            </ul>
                        </Alert>
                    </div>
                )}
                {error && <div className="mb-5"><Alert>{error}</Alert></div>}
                {success && <div className="mb-5"><Alert variant="success">{success}</Alert></div>}

                <Card className="animate-fade-in-scale space-y-5 p-6">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <Field label="Name" required>
                            <Input value={facts.name} onChange={v => setFacts({ ...facts, name: v })} required />
                        </Field>
                        <Field label="College" required>
                            <Input value={facts.college} onChange={v => setFacts({ ...facts, college: v })} required />
                        </Field>
                        <Field label="Degree">
                            <Input value={facts.degree} onChange={v => setFacts({ ...facts, degree: v })} />
                        </Field>
                        <Field label="City">
                            <Input value={facts.city || ''} onChange={v => setFacts({ ...facts, city: v })} />
                        </Field>
                        <Field label="Graduation year">
                            <Input type="number" value={String(facts.grad_year || '')} onChange={v => setFacts({ ...facts, grad_year: parseInt(v) || 0 })} />
                        </Field>
                    </div>

                    <ListField label="Skills" values={facts.skills} onChange={v => setFacts({ ...facts, skills: v })} />
                    <ListField label="Past companies" values={facts.companies} onChange={v => setFacts({ ...facts, companies: v })} />
                    <ListField label="Positions" values={facts.positions} onChange={v => setFacts({ ...facts, positions: v })} />
                    <ListField label="Interests" values={facts.interests} onChange={v => setFacts({ ...facts, interests: v })} />
                    <ListField label="Achievements" values={facts.achievements} onChange={v => setFacts({ ...facts, achievements: v })} />

                    <div className="flex flex-wrap gap-2 border-t border-ink-100 pt-5">
                        <Button onClick={onSave} disabled={saving} variant="secondary">
                            {saving ? 'Saving…' : 'Save edits'}
                        </Button>
                        <Button onClick={onConfirm} disabled={confirming || !facts.name || !facts.college}>
                            {confirming ? 'Confirming…' : 'Confirm & find matches →'}
                        </Button>
                    </div>
                </Card>
            </div>
        </div>
    );
}

function ListField({ label, values, onChange }: { label: string; values: string[]; onChange: (v: string[]) => void }) {
    return (
        <Field label={label} hint="comma separated">
            <Input
                value={values.join(', ')}
                onChange={v => onChange(v.split(',').map(x => x.trim()).filter(Boolean))}
            />
        </Field>
    );
}
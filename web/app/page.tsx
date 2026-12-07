'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner } from '@/components/ui';
import type { ProfileFacts } from '@/lib/types';

export default function HomePage() {
    const router = useRouter();
    const [mode, setMode] = useState<'upload' | 'manual'>('upload');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const [file, setFile] = useState<File | null>(null);

    const [manual, setManual] = useState({
        name: '', college: '', city: '', skills: '', companies: '', interests: '',
    });

    async function onSubmitFile(e: React.FormEvent) {
        e.preventDefault();
        if (!file) return;
        setBusy(true); setError(null);
        try {
            const p = await api.createProfileFromFile(file);
            router.push(`/profiles/${p.id}`);
        } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
            setBusy(false);
        }
    }

    async function onSubmitManual(e: React.FormEvent) {
        e.preventDefault();
        setBusy(true); setError(null);
        try {
            const facts: ProfileFacts = {
                name: manual.name,
                college: manual.college,
                city: manual.city,
                degree: '',
                grad_year: 0,
                skills: split(manual.skills),
                companies: split(manual.companies),
                projects: [],
                positions: [],
                interests: split(manual.interests),
                achievements: [],
            };
            const p = await api.createProfileFromFacts(facts);
            router.push(`/profiles/${p.id}`);
        } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
            setBusy(false);
        }
    }

    return (
        <div className="min-h-[calc(100vh-56px)] bg-gradient-to-br from-trello-blue to-trello-blue-dark">
            <div className="mx-auto max-w-3xl px-4 py-16">
                <div className="mb-8 text-center text-white">
                    <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">Find the right founders.</h1>
                    <p className="mt-2 text-white/90">
                        Upload your CV and we&apos;ll match you with startups in India where you have a real connection.
                    </p>
                </div>

                <div className="rounded-xl bg-white p-6 shadow-list">
                    <div className="mb-5 flex gap-1 rounded bg-trello-bg p-1">
                        <Tab active={mode === 'upload'} onClick={() => setMode('upload')}>Upload CV</Tab>
                        <Tab active={mode === 'manual'} onClick={() => setMode('manual')}>Enter manually</Tab>
                    </div>

                    {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                    {mode === 'upload' ? (
                        <form onSubmit={onSubmitFile} className="space-y-4">
                            <label className="block">
                <span className="mb-2 block text-sm font-medium text-trello-navy">
                  CV (PDF, DOCX or TXT, max 5 MB)
                </span>
                                <input
                                    type="file"
                                    accept=".pdf,.docx,.txt,.md"
                                    onChange={e => setFile(e.target.files?.[0] ?? null)}
                                    className="block w-full rounded border border-trello-bg-hover-2 bg-trello-bg/50 px-3 py-2 text-sm file:mr-3 file:rounded file:border-0 file:bg-trello-blue file:px-3 file:py-1 file:text-white"
                                />
                            </label>
                            <Button type="submit" disabled={!file || busy}>
                                {busy ? <Spinner label="Parsing…" /> : 'Parse CV'}
                            </Button>
                            <p className="text-xs text-trello-gray">
                                We use a rule-based parser to extract education, work history, skills and interests.
                                You can edit every field on the next screen before matching.
                            </p>
                        </form>
                    ) : (
                        <form onSubmit={onSubmitManual} className="space-y-4">
                            <div className="grid gap-3 sm:grid-cols-2">
                                <Field label="Name" value={manual.name} onChange={v => setManual(s => ({ ...s, name: v }))} required />
                                <Field label="College" value={manual.college} onChange={v => setManual(s => ({ ...s, college: v }))} required />
                                <Field label="City" value={manual.city} onChange={v => setManual(s => ({ ...s, city: v }))} />
                                <Field label="Past companies (comma separated)" value={manual.companies} onChange={v => setManual(s => ({ ...s, companies: v }))} />
                                <Field label="Skills (comma separated)" value={manual.skills} onChange={v => setManual(s => ({ ...s, skills: v }))} />
                                <Field label="Interests (comma separated)" value={manual.interests} onChange={v => setManual(s => ({ ...s, interests: v }))} />
                            </div>
                            <Button type="submit" disabled={!manual.name || !manual.college || busy}>
                                {busy ? <Spinner label="Creating…" /> : 'Create profile'}
                            </Button>
                        </form>
                    )}
                </div>
            </div>
        </div>
    );
}

function Tab({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            onClick={onClick}
            className={`flex-1 rounded px-3 py-1.5 text-sm font-medium transition-colors ${
                active ? 'bg-white text-trello-navy shadow-card' : 'text-trello-gray hover:text-trello-navy'
            }`}
        >
            {children}
        </button>
    );
}

function Field({ label, value, onChange, required }: { label: string; value: string; onChange: (v: string) => void; required?: boolean }) {
    return (
        <label className="block">
            <span className="mb-1 block text-xs font-medium text-trello-gray">{label}{required && ' *'}</span>
            <input
                type="text"
                value={value}
                onChange={e => onChange(e.target.value)}
                required={required}
                className="block w-full rounded border border-trello-bg-hover-2 px-3 py-2 text-sm focus:border-trello-blue"
            />
        </label>
    );
}

function split(s: string): string[] {
    return s.split(',').map(x => x.trim()).filter(Boolean);
}
'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Input, Field, Card } from '@/components/ui';
import type { ProfileFacts } from '@/lib/types';

export default function HomePage() {
    const router = useRouter();
    const [mode, setMode] = useState<'upload' | 'manual'>('upload');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [file, setFile] = useState<File | null>(null);
    const [dragging, setDragging] = useState(false);
    const [manual, setManual] = useState({
        name: '', college: '', city: '', skills: '', companies: '', interests: '',
    });

    async function submitFile(e: React.FormEvent) {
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

    async function submitManual(e: React.FormEvent) {
        e.preventDefault();
        setBusy(true); setError(null);
        try {
            const facts: ProfileFacts = {
                name: manual.name, college: manual.college, city: manual.city,
                degree: '', grad_year: 0,
                skills: split(manual.skills), companies: split(manual.companies),
                projects: [], positions: [], interests: split(manual.interests), achievements: [],
            };
            const p = await api.createProfileFromFacts(facts);
            router.push(`/profiles/${p.id}`);
        } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
            setBusy(false);
        }
    }

    return (
        <div className="surface-dark min-h-[calc(100vh-56px)]">
            <div className="mx-auto max-w-2xl px-4 py-16 sm:py-24">
                <div className="animate-fade-in-up mb-10 text-center">
          <span className="mb-4 inline-flex items-center gap-1.5 rounded-full border border-white/10 bg-white/5 px-3 py-1 text-xs font-medium text-white/80 backdrop-blur">
            <span className="h-1.5 w-1.5 rounded-full bg-success-500 animate-pulse-soft" />
            Cold outreach for Indian startups
          </span>
                    <h1 className="text-3xl font-bold tracking-tight text-white sm:text-4xl">
                        Find the right founders.
                    </h1>
                    <p className="mx-auto mt-3 max-w-lg text-[15px] leading-relaxed text-white/70">
                        Upload your CV. We match you with founders at early-stage Indian startups
                        where you share a real connection — college, city, employer, or shared work.
                    </p>
                </div>

                <Card className="animate-fade-in-scale overflow-hidden p-0">
                    <div className="flex border-b border-ink-200 bg-ink-50">
                        <Tab active={mode === 'upload'} onClick={() => setMode('upload')}>Upload CV</Tab>
                        <Tab active={mode === 'manual'} onClick={() => setMode('manual')}>Enter manually</Tab>
                    </div>

                    <div className="p-6">
                        {error && <div className="mb-4"><Alert>{error}</Alert></div>}

                        {mode === 'upload' ? (
                            <form onSubmit={submitFile} className="space-y-5">
                                <label
                                    onDragOver={e => { e.preventDefault(); setDragging(true); }}
                                    onDragLeave={() => setDragging(false)}
                                    onDrop={e => {
                                        e.preventDefault();
                                        setDragging(false);
                                        if (e.dataTransfer.files[0]) setFile(e.dataTransfer.files[0]);
                                    }}
                                    className={`flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed px-6 py-10 text-center transition-all duration-200 cursor-pointer ${
                                        dragging
                                            ? 'border-brand-500 bg-brand-50'
                                            : file
                                                ? 'border-brand-300 bg-brand-50/40'
                                                : 'border-ink-200 hover:border-ink-300 hover:bg-ink-50'
                                    }`}
                                >
                                    <input
                                        type="file"
                                        accept=".pdf,.docx,.txt,.md"
                                        onChange={e => setFile(e.target.files?.[0] ?? null)}
                                        className="sr-only"
                                    />
                                    <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-white shadow-sm">
                                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="text-brand-600">
                                            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12" strokeLinecap="round" strokeLinejoin="round" />
                                        </svg>
                                    </div>
                                    <div>
                                        <p className="text-sm font-medium text-ink-900">
                                            {file ? file.name : 'Drop your CV here, or click to browse'}
                                        </p>
                                        <p className="mt-0.5 text-xs text-ink-500">
                                            {file ? `${(file.size / 1024).toFixed(0)} KB · ready to parse` : 'PDF, DOCX or TXT · up to 5 MB'}
                                        </p>
                                    </div>
                                </label>

                                <Button type="submit" disabled={!file || busy} size="lg" fullWidth>
                                    {busy ? 'Parsing…' : 'Parse CV →'}
                                </Button>
                                <p className="text-center text-xs text-ink-500">
                                    Rule-based extraction. Every field stays editable before we match.
                                </p>
                            </form>
                        ) : (
                            <form onSubmit={submitManual} className="space-y-4">
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <Field label="Name" required>
                                        <Input value={manual.name} onChange={v => setManual(s => ({ ...s, name: v }))} required />
                                    </Field>
                                    <Field label="College" required>
                                        <Input value={manual.college} onChange={v => setManual(s => ({ ...s, college: v }))} required />
                                    </Field>
                                    <Field label="City">
                                        <Input value={manual.city} onChange={v => setManual(s => ({ ...s, city: v }))} />
                                    </Field>
                                    <Field label="Past companies" hint="comma separated">
                                        <Input value={manual.companies} onChange={v => setManual(s => ({ ...s, companies: v }))} />
                                    </Field>
                                    <Field label="Skills" hint="comma separated">
                                        <Input value={manual.skills} onChange={v => setManual(s => ({ ...s, skills: v }))} />
                                    </Field>
                                    <Field label="Interests" hint="comma separated">
                                        <Input value={manual.interests} onChange={v => setManual(s => ({ ...s, interests: v }))} />
                                    </Field>
                                </div>
                                <Button type="submit" disabled={!manual.name || !manual.college || busy} size="lg" fullWidth>
                                    {busy ? 'Creating…' : 'Continue →'}
                                </Button>
                            </form>
                        )}
                    </div>
                </Card>
            </div>
        </div>
    );
}

function Tab({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            onClick={onClick}
            className={`relative flex-1 px-4 py-3 text-sm font-medium transition-colors ${
                active ? 'text-ink-900' : 'text-ink-500 hover:text-ink-700'
            }`}
        >
            {children}
            {active && (
                <span className="absolute inset-x-0 bottom-0 h-0.5 bg-brand-600 animate-fade-in" />
            )}
        </button>
    );
}

function split(s: string): string[] {
    return s.split(',').map(x => x.trim()).filter(Boolean);
}
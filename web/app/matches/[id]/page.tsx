'use client';

import { useEffect, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { Button, Alert, Spinner, EmptyState, Card, Field, Input, Textarea, Select, Badge } from '@/components/ui';
import type { Draft, Project, TestSendResult } from '@/lib/types';

export default function DraftPage({ params }: { params: { id: string } }) {
    const { id } = params;
    const [draft, setDraft] = useState<Draft | null>(null);
    const [projects, setProjects] = useState<Project[]>([]);
    const [projectIndex, setProjectIndex] = useState(-1);
    const [loading, setLoading] = useState(true);
    const [generating, setGenerating] = useState(false);
    const [saving, setSaving] = useState(false);
    const [sending, setSending] = useState(false);
    const [subject, setSubject] = useState('');
    const [body, setBody] = useState('');
    const [sent, setSent] = useState<TestSendResult | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [notFound, setNotFound] = useState(false);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const d = await api.getDraft(id);
                if (cancelled) return;
                setDraft(d); setSubject(d.subject); setBody(d.edited_body || d.body);
                setProjectIndex(d.featured_project_index);
                try {
                    const p = await api.getProfile(d.profile_id);
                    if (!cancelled) setProjects(p.facts.projects || []);
                } catch { /* picker stays empty */ }
            } catch (e) {
                if (e instanceof ApiError && e.status === 404) setNotFound(true);
                else setError(e instanceof ApiError ? e.message : String(e));
            } finally {
                if (!cancelled) setLoading(false);
            }
        })();
        return () => { cancelled = true; };
    }, [id]);

    async function applyDraft(d: Draft) {
        setDraft(d); setSubject(d.subject); setBody(d.edited_body || d.body);
        setProjectIndex(d.featured_project_index);
        if (projects.length === 0 && d.profile_id) {
            try {
                const p = await api.getProfile(d.profile_id);
                setProjects(p.facts.projects || []);
            } catch { /* ignore */ }
        }
    }

    async function onGenerate(force = false) {
        setGenerating(true); setError(null); setNotFound(false);
        try {
            const d = await api.createDraft(id, projectIndex, force);
            await applyDraft(d);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setGenerating(false); }
    }

    async function onProjectChange(newIndex: number) {
        if (newIndex === projectIndex) return;
        const hasEdits = !!draft && body !== draft.body;
        if (hasEdits && !window.confirm('Regenerating will discard your edits. Continue?')) return;
        setGenerating(true); setError(null);
        try {
            const d = await api.createDraft(id, newIndex, true);
            await applyDraft(d);
        } catch (e) {
            if (draft) setProjectIndex(draft.featured_project_index);
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setGenerating(false); }
    }

    async function onSave() {
        if (!draft) return;
        setSaving(true); setError(null);
        try {
            const d = await api.updateDraft(draft.id, subject, body);
            setDraft(d);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setSaving(false); }
    }

    async function onSend() {
        if (!draft) return;
        setSending(true); setError(null);
        try {
            const r = await api.testSend(draft.id);
            setSent(r);
        } catch (e) {
            setError(e instanceof ApiError ? e.message : String(e));
        } finally { setSending(false); }
    }

    if (loading) return <div className="mx-auto max-w-3xl px-4 py-16"><Spinner label="Loading…" /></div>;

    if (notFound) {
        return (
            <div className="mx-auto max-w-3xl px-4 py-16">
                <Card className="p-8">
                    <EmptyState
                        title="No draft yet"
                        description="Generate a personalised email based on the shared facts between you and this founder."
                        action={<Button onClick={() => onGenerate(false)} disabled={generating}>{generating ? 'Generating…' : 'Generate draft'}</Button>}
                    />
                </Card>
                {error && <div className="mt-4"><Alert>{error}</Alert></div>}
            </div>
        );
    }

    if (!draft) return <div className="mx-auto max-w-3xl px-4 py-16"><Alert>{error || 'Draft not found'}</Alert></div>;

    const report = draft.validator_report;
    const canSend = report.ok;
    const hasEdits = body !== draft.body;

    return (
        <div className="min-h-[calc(100vh-56px)] bg-ink-50">
            <div className="mx-auto max-w-3xl px-4 py-8">
                <div className="animate-fade-in mb-4 flex items-center justify-between">
                    <Button variant="ghost" size="sm" onClick={() => window.history.back()}>← Back</Button>
                    <Badge tone={draft.generator === 'llm' ? 'brand' : 'neutral'}>
                        {draft.generator === 'llm' ? 'LLM polished' : 'Template'}
                    </Badge>
                </div>

                {draft.fallback_reason && <div className="mb-4 animate-fade-in"><Alert variant="info">{draft.fallback_reason}</Alert></div>}
                {error && <div className="mb-4 animate-fade-in"><Alert>{error}</Alert></div>}
                {sent && (
                    <div className="mb-4 animate-fade-in">
                        <Alert variant="success">
                            Sent to <strong>{sent.sent_to}</strong>.{' '}
                            {sent.mailpit_url && <a href={sent.mailpit_url} target="_blank" rel="noreferrer" className="underline">Open Mailpit</a>}
                        </Alert>
                    </div>
                )}

                {!report.ok && report.issues && report.issues.length > 0 && (
                    <div className="mb-4 animate-fade-in rounded-lg border border-danger-200 bg-danger-50 p-4">
                        <p className="text-sm font-medium text-danger-700">Unverified claims</p>
                        <ul className="mt-2 space-y-1.5">
                            {report.issues.map((issue, i) => (
                                <li key={i} className="flex items-start gap-2 text-sm">
                  <span className={`mt-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${issue.severity === 'error' ? 'bg-danger-600 text-white' : 'bg-warn-500 text-white'}`}>
                    {issue.severity}
                  </span>
                                    <span className="text-ink-700"><strong className="text-ink-900">{issue.claim}</strong> — {issue.message}</span>
                                </li>
                            ))}
                        </ul>
                    </div>
                )}

                <Card className="animate-fade-in-up p-6 space-y-5">
                    {projects.length > 0 && (
                        <Field label="Featured project" hint={hasEdits ? 'regenerates · discards edits' : undefined}>
                            <Select value={projectIndex} onChange={v => onProjectChange(parseInt(v, 10))} disabled={generating}>
                                <option value={-1}>Auto-select (strongest fit)</option>
                                {projects.map((p, i) => {
                                    // Split by common separators to get just the core title
                                    const shortName = p.name.split('|')[0].split('–')[0].split(' - ')[0].trim();
                                    return (
                                        <option key={i} value={i}>
                                            {shortName.length > 50 ? shortName.slice(0, 47) + '…' : shortName}
                                        </option>
                                    );
                                })}
                            </Select>                        </Field>
                    )}

                    <Field label="Subject">
                        <Input value={subject} onChange={setSubject} maxLength={200} />
                    </Field>

                    <Field label="Body" hint={`${body.length} / 5000`}>
                        <Textarea value={body} onChange={setBody} rows={14} maxLength={5000} />
                    </Field>

                    <div className="flex flex-wrap items-center gap-2 border-t border-ink-100 pt-5">
                        <Button onClick={onSave} disabled={saving} variant="secondary">{saving ? 'Saving…' : 'Save edits'}</Button>
                        <Button onClick={onSend} disabled={!canSend || sending}>{sending ? 'Sending…' : 'Test-send to yourself'}</Button>
                        <Button onClick={() => onGenerate(true)} disabled={generating} variant="ghost">{generating ? 'Regenerating…' : 'Regenerate'}</Button>
                        {!canSend && <span className="ml-auto text-xs text-danger-600">Fix flagged claims before sending</span>}
                    </div>
                </Card>
            </div>
        </div>
    );
}
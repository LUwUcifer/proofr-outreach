import type { Metadata } from 'next';
import './globals.css';
import { Header } from '@/components/Header';

export const metadata: Metadata = {
    title: 'Proofr · Cold outreach for Indian startups',
    description: 'Find the right founders, draft the right email, track the reply.',
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
    return (
        <html lang="en">
        <body>
        <Header />
        <main>{children}</main>
        </body>
        </html>
    );
}
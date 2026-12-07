import type { Config } from 'tailwindcss';

const config: Config = {
    content: [
        './app/**/*.{ts,tsx}',
        './components/**/*.{ts,tsx}',
        './lib/**/*.{ts,tsx}',
    ],
    theme: {
        extend: {
            colors: {
                trello: {
                    blue: '#0079BF',
                    'blue-dark': '#026AA7',
                    'blue-hover': '#005C91',
                    navy: '#172B4D',
                    'navy-dark': '#091E42',
                    gray: '#5E6C84',
                    'gray-light': '#97A0AF',
                    'gray-lighter': '#B3BAC5',
                    bg: '#EBECF0',
                    'bg-hover': '#DFE1E6',
                    'bg-hover-2': '#C1C7D0',
                    green: '#61BD4F',
                    'green-hover': '#4D9C3E',
                    yellow: '#FFAB00',
                    red: '#EB5A46',
                    purple: '#6554C0',
                },
            },
            boxShadow: {
                card: '0 1px 0 rgba(9,30,66,.25)',
                'card-hover': '0 2px 4px rgba(9,30,66,.15), 0 1px 2px rgba(9,30,66,.1)',
                list: '0 2px 8px rgba(9,30,66,.15)',
            },
            fontFamily: {
                sans: [
                    '-apple-system', 'BlinkMacSystemFont', 'Segoe UI', 'Roboto',
                    'Helvetica Neue', 'Arial', 'sans-serif',
                ],
            },
        },
    },
    plugins: [],
};

export default config;
/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        hbase: '#f59e0b',
        cassandra: '#06b6d4',
        scylla: '#8b5cf6',
      },
    },
  },
  plugins: [],
}


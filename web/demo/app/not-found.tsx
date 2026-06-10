export default function NotFound() {
  return (
    <div className="mx-auto my-24 max-w-md rounded-2xl border border-slate-200 bg-white p-8 text-center shadow-sm">
      <h1 className="text-5xl font-bold tracking-tight text-slate-900">404</h1>
      <p className="mt-3 text-slate-600">No published story lives at this address.</p>
      <a href="/" className="mt-6 inline-block rounded-full bg-accent-600 px-5 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-accent-500">
        Back home
      </a>
    </div>
  );
}

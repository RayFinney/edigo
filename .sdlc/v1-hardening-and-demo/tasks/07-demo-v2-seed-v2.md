# Task 07 - Demo website v2 + seed v2

- web/demo: Tailwind v4 (postcss plugin, globals @import tailwindcss + small theme), modern design: sticky translucent header (brand, nav Home/Blog, lang switcher), hero (full-bleed image w/ srcset+format=auto, gradient overlay, headline/tagline/CTA buttons), feature grid (icon+title+body cards), quote band, CTA band, image component, text sections (prose), footer; blog index (component or route listing blog/ stories via fetchStories: cover image, title, excerpt, date) + blog post layout (cover, prose body).
- components map: page, hero, feature_grid + feature, quote, cta, text_section, image, blog_post. All editable() annotated. assetSrcSet helper. Keep h1 in hero (e2e relies on h1 + data-testids in studio only).
- seed v2 per requirements (types incl. blog_post {title, cover (link), excerpt textarea, body bloks}; blog folder + 2 posts en/de; 3 generated PNGs: hero 1920x960, covers 1280x720; idempotent).
- Keep: force-dynamic, preview route untouched, ClientBridge pattern, CSP config, PORT-aware start (task 04).
Commit: task 07: demo website v2 + seed v2.

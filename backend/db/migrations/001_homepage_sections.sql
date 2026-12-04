-- Add editable homepage copy to an existing marketplace database.
CREATE TABLE IF NOT EXISTS homepage_sections (
    section_key TEXT PRIMARY KEY
        CHECK (section_key IN ('hero', 'best_sellers', 'featured_offers')),
    title TEXT NOT NULL,
    eyebrow TEXT,
    description TEXT,
    image_url TEXT,
    cta_label TEXT,
    product_id BIGINT REFERENCES products (id) ON DELETE SET NULL,
    display_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

INSERT INTO homepage_sections
    (section_key, title, eyebrow, description, image_url, cta_label, product_id, display_order)
VALUES
    ('hero', 'Your next adventure starts here', 'PIXEL MARKET',
        'Discover hand-picked games and digital essentials from independent sellers.',
        'https://placehold.co/1600x600?text=Featured+Games', 'Explore the collection',
        (SELECT id FROM products ORDER BY id LIMIT 1), 1),
    ('best_sellers', 'Best Sellers', NULL, NULL, NULL, NULL, NULL, 2),
    ('featured_offers', 'Featured offers', NULL, NULL, NULL, NULL, NULL, 3)
ON CONFLICT (section_key) DO NOTHING;
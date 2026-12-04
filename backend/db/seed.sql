-- Demonstration inventory for a fresh database after schema.sql is applied.
-- All accounts, prices, ratings, images, and codes are fictional sample data.
-- The DEMO-prefixed codes are intentionally not redeemable on any platform.

INSERT INTO users (id, email, password_hash, display_name, account_type) VALUES
    (1, 'seller.one@example.test', 'not-a-real-password-hash', 'Pixel Supply', 'seller'),
    (2, 'seller.two@example.test', 'not-a-real-password-hash', 'Northstar Games', 'seller'),
    (3, 'seller.three@example.test', 'not-a-real-password-hash', 'Key Harbor', 'seller'),
    (4, 'seller.four@example.test', 'not-a-real-password-hash', 'Redwood Digital', 'seller'),
    (5, 'seller.five@example.test', 'not-a-real-password-hash', 'Orbit Market', 'seller'),
    (6, 'seller.six@example.test', 'not-a-real-password-hash', 'Blue Lantern', 'seller'),
    (7, 'customer@example.test', 'not-a-real-password-hash', 'Sample Customer', 'customer');

INSERT INTO products
    (id, title, description, platform, region, category, cover_image_url, is_featured)
VALUES
    (1, 'Hollow Knight', 'Explore a hand-drawn kingdom beneath the town of Dirtmouth.', 'Steam', 'Global', 'Game', 'https://placehold.co/600x800?text=Hollow+Knight', TRUE),
    (2, 'Hades', 'Battle out of the Underworld in this action roguelike.', 'Steam', 'Global', 'Game', 'https://placehold.co/600x800?text=Hades', TRUE),
    (3, 'Stardew Valley', 'Build a farm and a new life in a welcoming valley.', 'Steam', 'Global', 'Game', 'https://placehold.co/600x800?text=Stardew+Valley', FALSE),
    (4, U&'Steam Wallet \20AC20', U&'Add \20AC20 of wallet credit to a Steam account.', 'Steam', 'Europe', 'Gift Card', 'https://placehold.co/600x800?text=Steam+Wallet', TRUE),
    (5, 'Astro Bot', 'Join Astro on a playful platforming adventure.', 'PSN', 'Europe', 'Game', 'https://placehold.co/600x800?text=Astro+Bot', TRUE),
    (6, 'Ghost of Tsushima Director''s Cut', 'Explore Tsushima and Iki Island in this action adventure.', 'PSN', 'Europe', 'Game', 'https://placehold.co/600x800?text=Ghost+of+Tsushima', FALSE),
    (7, 'PlayStation Store €25', 'Add €25 of PlayStation Store credit.', 'PSN', 'Europe', 'Gift Card', 'https://placehold.co/600x800?text=PlayStation+Store', TRUE),
    (8, 'Elden Ring: Shadow of the Erdtree', 'Expand the adventure with the Shadow of the Erdtree add-on.', 'PSN', 'Europe', 'DLC', 'https://placehold.co/600x800?text=Shadow+of+the+Erdtree', FALSE),
    (9, 'Forza Horizon 5', 'Race across a large open-world interpretation of Mexico.', 'Xbox', 'Europe', 'Game', 'https://placehold.co/600x800?text=Forza+Horizon+5', TRUE),
    (10, 'Sea of Thieves', 'Sail with a crew and discover an open-world pirate adventure.', 'Xbox', 'Global', 'Game', 'https://placehold.co/600x800?text=Sea+of+Thieves', FALSE),
    (11, 'Xbox Gift Card €25', 'Add €25 of Xbox account balance.', 'Xbox', 'Europe', 'Gift Card', 'https://placehold.co/600x800?text=Xbox+Gift+Card', TRUE),
    (12, 'Minecraft Dungeons: Hero Pass', 'Add the Hero Pass content for Minecraft Dungeons.', 'Xbox', 'Europe', 'DLC', 'https://placehold.co/600x800?text=Minecraft+Dungeons', FALSE),
    (13, 'The Legend of Zelda: Tears of the Kingdom', 'Explore the land and skies of Hyrule in this adventure.', 'Nintendo', 'Europe', 'Game', 'https://placehold.co/600x800?text=Tears+of+the+Kingdom', TRUE),
    (14, 'Mario Kart 8 Deluxe', 'Race with familiar characters across classic and new tracks.', 'Nintendo', 'Europe', 'Game', 'https://placehold.co/600x800?text=Mario+Kart+8+Deluxe', TRUE),
    (15, 'Nintendo eShop €25', 'Add €25 of Nintendo eShop credit.', 'Nintendo', 'Europe', 'Gift Card', 'https://placehold.co/600x800?text=Nintendo+eShop', FALSE);

-- Homepage text and hero art are editable database content, not frontend copy.
INSERT INTO homepage_sections
    (section_key, title, eyebrow, description, image_url, cta_label, product_id, display_order)
VALUES
    ('hero', 'Your next adventure starts here', 'PIXEL MARKET',
        'Discover hand-picked games and digital essentials from independent sellers.',
        'https://placehold.co/1600x600?text=Featured+Games', 'Explore the collection', 1, 1),
    ('best_sellers', 'Best Sellers', NULL, NULL, NULL, NULL, NULL, 2),
    ('featured_offers', 'Featured offers', NULL, NULL, NULL, NULL, NULL, 3);

-- Every product has two independent seller offers with different prices/ratings.
INSERT INTO seller_offers
    (id, product_id, seller_id, price, currency, seller_rating, rating_count)
VALUES
    (1, 1, 1, 14.99, 'EUR', 4.92, 184), (2, 1, 2, 15.49, 'EUR', 4.78, 96),
    (3, 2, 3, 23.99, 'EUR', 4.88, 241), (4, 2, 4, 24.49, 'EUR', 4.95, 132),
    (5, 3, 5, 12.99, 'EUR', 4.81, 315), (6, 3, 6, 13.49, 'EUR', 4.73, 78),
    (7, 4, 1, 20.00, 'EUR', 4.92, 184), (8, 4, 3, 20.39, 'EUR', 4.88, 241),
    (9, 5, 2, 59.99, 'EUR', 4.78, 96), (10, 5, 5, 60.49, 'EUR', 4.81, 315),
    (11, 6, 4, 49.99, 'EUR', 4.95, 132), (12, 6, 6, 50.79, 'EUR', 4.73, 78),
    (13, 7, 1, 25.00, 'EUR', 4.92, 184), (14, 7, 4, 25.49, 'EUR', 4.95, 132),
    (15, 8, 3, 39.99, 'EUR', 4.88, 241), (16, 8, 5, 40.49, 'EUR', 4.81, 315),
    (17, 9, 2, 59.99, 'EUR', 4.78, 96), (18, 9, 6, 60.99, 'EUR', 4.73, 78),
    (19, 10, 1, 39.99, 'EUR', 4.92, 184), (20, 10, 5, 40.49, 'EUR', 4.81, 315),
    (21, 11, 3, 25.00, 'EUR', 4.88, 241), (22, 11, 6, 25.49, 'EUR', 4.73, 78),
    (23, 12, 2, 9.99, 'EUR', 4.78, 96), (24, 12, 4, 10.49, 'EUR', 4.95, 132),
    (25, 13, 1, 69.99, 'EUR', 4.92, 184), (26, 13, 6, 70.99, 'EUR', 4.73, 78),
    (27, 14, 3, 49.99, 'EUR', 4.88, 241), (28, 14, 5, 50.49, 'EUR', 4.81, 315),
    (29, 15, 2, 25.00, 'EUR', 4.78, 96), (30, 15, 4, 25.49, 'EUR', 4.95, 132);

-- Create two clearly fictional available codes for every offer. The code parts
-- include platform, product, offer, and slot identifiers for easy test fixtures.
INSERT INTO digital_keys (seller_offer_id, activation_code)
SELECT
    offer.id,
    'DEMO-' || UPPER(product.platform) || '-P' || LPAD(product.id::TEXT, 2, '0')
        || '-O' || LPAD(offer.id::TEXT, 2, '0') || '-K' || slot.key_number || '-X7Q9M2'
FROM seller_offers AS offer
JOIN products AS product ON product.id = offer.product_id
CROSS JOIN GENERATE_SERIES(1, 2) AS slot(key_number)
ORDER BY offer.id, slot.key_number;

-- Explicit IDs above require advancing their identity sequences before inserts
-- are made by the application.
SELECT SETVAL(PG_GET_SERIAL_SEQUENCE('users', 'id'), (SELECT MAX(id) FROM users));
SELECT SETVAL(PG_GET_SERIAL_SEQUENCE('products', 'id'), (SELECT MAX(id) FROM products));
SELECT SETVAL(PG_GET_SERIAL_SEQUENCE('seller_offers', 'id'), (SELECT MAX(id) FROM seller_offers));
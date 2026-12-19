-- Local development seed data for the car-selling template app.
-- Idempotent on SQLite: safe to run more than once.
-- Demo account: seller@example.com / correct horse battery staple
-- Run with: mise run db:seed

BEGIN;

INSERT OR IGNORE INTO users (
    id, email, name, role, password_hash, email_verified_at, metadata,
    failed_login_attempts, locked_until, created_at, updated_at
) VALUES (
    '0190f8c0-1000-7000-8000-000000000001',
    'seller@example.com',
    'Demo Seller',
    'user',
    '$argon2id$v=19$m=65536,t=3,p=2$1R/VFP34AQq7Acb043jdRg$WDfAk45p7V0VQfOQBtawJdyyMb3CWtgSoDjtlIpA5qU',
    '2026-06-01 09:00:00 +0000 UTC',
    '{}',
    0,
    NULL,
    '2026-06-01 09:00:00 +0000 UTC',
    '2026-06-01 09:00:00 +0000 UTC'
);

INSERT OR IGNORE INTO cars (
    id, make, model, year, price, mileage, description, image_url, seller_id, created_at, updated_at
) VALUES
(
    '0190f8c0-0006-7000-8000-000000000006',
    'Mazda', 'MX-5 Miata', 2017, 14800, 51300,
    'Lightweight roadster with limited-slip differential and a soft top.',
    'https://images.unsplash.com/photo-1489824904134-891ab64532f1?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-06 09:00:00 +0000 UTC', '2026-06-06 09:00:00 +0000 UTC'
),
(
    '0190f8c0-0005-7000-8000-000000000005',
    'Tesla', 'Model 3 Long Range', 2022, 34500, 21900,
    'Dual motor, long range battery, tinted glass roof.',
    'https://images.unsplash.com/photo-1560958089-b8a1929cea89?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-05 09:00:00 +0000 UTC', '2026-06-05 09:00:00 +0000 UTC'
),
(
    '0190f8c0-0004-7000-8000-000000000004',
    'Subaru', 'Outback 2.5i', 2018, 16750, 68100,
    'All-wheel drive wagon with roof rails and heated seats.',
    'https://images.unsplash.com/photo-1502877338535-766e1452684a?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-04 09:00:00 +0000 UTC', '2026-06-04 09:00:00 +0000 UTC'
),
(
    '0190f8c0-0003-7000-8000-000000000003',
    'Ford', 'Mustang GT', 2020, 36900, 18250,
    'Six-speed manual coupe, garage kept, performance package.',
    'https://images.unsplash.com/photo-1494976388531-d1058494cdd8?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-03 09:00:00 +0000 UTC', '2026-06-03 09:00:00 +0000 UTC'
),
(
    '0190f8c0-0002-7000-8000-000000000002',
    'Honda', 'Civic EX', 2019, 19200, 44800,
    'Reliable commuter sedan with new tires and a clean interior.',
    'https://images.unsplash.com/photo-1552519507-da3b142c6e3d?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-02 09:00:00 +0000 UTC', '2026-06-02 09:00:00 +0000 UTC'
),
(
    '0190f8c0-0001-7000-8000-000000000001',
    'Toyota', 'RAV4 XLE', 2021, 28500, 32400,
    'One-owner SUV with adaptive cruise control, Apple CarPlay and a full service history.',
    'https://images.unsplash.com/photo-1503376780353-7e6692767b70?auto=format&fit=crop&w=1200&q=80',
    '0190f8c0-1000-7000-8000-000000000001',
    '2026-06-01 09:00:00 +0000 UTC', '2026-06-01 09:00:00 +0000 UTC'
);

-- Backfill image URLs and ownership on databases seeded before those columns existed.
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1489824904134-891ab64532f1?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0006-7000-8000-000000000006' AND image_url = '';
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1560958089-b8a1929cea89?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0005-7000-8000-000000000005' AND image_url = '';
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1502877338535-766e1452684a?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0004-7000-8000-000000000004' AND image_url = '';
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1494976388531-d1058494cdd8?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0003-7000-8000-000000000003' AND image_url = '';
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1552519507-da3b142c6e3d?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0002-7000-8000-000000000002' AND image_url = '';
UPDATE cars SET image_url = 'https://images.unsplash.com/photo-1503376780353-7e6692767b70?auto=format&fit=crop&w=1200&q=80' WHERE id = '0190f8c0-0001-7000-8000-000000000001' AND image_url = '';
UPDATE cars SET seller_id = '0190f8c0-1000-7000-8000-000000000001' WHERE id IN (
    '0190f8c0-0001-7000-8000-000000000001',
    '0190f8c0-0002-7000-8000-000000000002',
    '0190f8c0-0003-7000-8000-000000000003',
    '0190f8c0-0004-7000-8000-000000000004',
    '0190f8c0-0005-7000-8000-000000000005',
    '0190f8c0-0006-7000-8000-000000000006'
) AND seller_id = '';

COMMIT;

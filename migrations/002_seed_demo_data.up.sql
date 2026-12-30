-- Clean fictional demo seed data for Finote (open-source showcase)
-- Persona: Nadia Kirana (fictional) — Multi-account realistic transactions (Jul - Dec 2026)

UPDATE settings SET value = 'Nadia Kirana' WHERE key = 'display_name';

-- Realistic starting balances distributed across multiple accounts
UPDATE accounts SET opening_balance = 3200000 WHERE id = 1; -- BCA
UPDATE accounts SET opening_balance = 3500000 WHERE id = 2; -- Mandiri
UPDATE accounts SET opening_balance = 1200000 WHERE id = 3; -- SeaBank
UPDATE accounts SET opening_balance = 1250000 WHERE id = 4; -- GoPay
UPDATE accounts SET opening_balance = 450000  WHERE id = 5; -- OVO
UPDATE accounts SET opening_balance = 1150000 WHERE id = 6; -- Dana
UPDATE accounts SET opening_balance = 850000  WHERE id = 7; -- Dompet Tunai

-- Demo transactions (IDs 1..30) across Bank, E-wallet, and Cash
-- Categories: 1=Makan, 2=Minuman, 3=Transport, 4=Belanja, 5=Listrik, 6=Air, 7=Internet,
--             8=Rumah, 9=Hadiah, 10=Olahraga, 11=Perjalanan, 12=Kuliah,
--             13=Gaji, 14=Freelance, 15=Hadiah(in), 16=Lainnya(in)
INSERT OR IGNORE INTO transactions (id, type, category_id, account_id, destination_account_id, amount, transaction_date, description) VALUES
    -- Juli 2026
    (1,  'income',   13, 1, NULL, 5500000, '2026-07-01', 'Gaji bulanan'),
    (2,  'expense',  8,  1, NULL, 1200000, '2026-07-03', 'Sewa kos bulanan'),
    (3,  'expense',  1,  4, NULL, 320000,  '2026-07-10', 'Makan & groceries'),
    (4,  'expense',  7,  4, NULL, 150000,  '2026-07-15', 'Paket internet bulanan'),
    (5,  'transfer', NULL, 1, 4,  500000,  '2026-07-16', 'Top up GoPay'),

    -- Agustus 2026
    (6,  'income',   13, 1, NULL, 5500000, '2026-08-01', 'Gaji bulanan'),
    (7,  'income',   14, 3, NULL, 1250000, '2026-08-12', 'Desain UI landing page'),
    (8,  'expense',  8,  1, NULL, 1200000, '2026-08-03', 'Sewa kos bulanan'),
    (9,  'expense',  4,  6, NULL, 485000,  '2026-08-18', 'Belanja kebutuhan bulanan'),
    (10, 'expense',  3,  5, NULL, 145000,  '2026-08-22', 'Transport harian'),

    -- September 2026
    (11, 'income',   13, 1, NULL, 5500000, '2026-09-01', 'Gaji bulanan'),
    (12, 'expense',  8,  1, NULL, 1200000, '2026-09-03', 'Sewa kos bulanan'),
    (13, 'expense',  5,  2, NULL, 250000,  '2026-09-09', 'Token listrik'),
    (14, 'expense',  10, 4, NULL, 300000,  '2026-09-14', 'Membership gym'),
    (15, 'expense',  1,  7, NULL, 215000,  '2026-09-20', 'Makan bersama teman'),

    -- Oktober 2026
    (16, 'income',   13, 1, NULL, 5500000, '2026-10-01', 'Gaji bulanan'),
    (17, 'expense',  8,  1, NULL, 1200000, '2026-10-03', 'Sewa kos bulanan'),
    (18, 'expense',  11, 2, NULL, 850000,  '2026-10-17', 'Tiket kereta liburan'),
    (19, 'expense',  2,  4, NULL, 135000,  '2026-10-21', 'Kopi & matcha mingguan'),
    (20, 'transfer', NULL, 1, 3,  1000000, '2026-10-25', 'Sisihkan tabungan ke SeaBank'),

    -- November 2026
    (21, 'income',   13, 1, NULL, 5500000, '2026-11-01', 'Gaji bulanan'),
    (22, 'income',   14, 3, NULL, 950000,  '2026-11-11', 'Proyek ilustrasi ikon'),
    (23, 'expense',  8,  1, NULL, 1200000, '2026-11-03', 'Sewa kos bulanan'),
    (24, 'expense',  4,  6, NULL, 420000,  '2026-11-19', 'Belanja perlengkapan kerja'),
    (25, 'expense',  12, 7, NULL, 180000,  '2026-11-24', 'Buku & kursus online'),

    -- Desember 2026
    (26, 'income',   13, 1, NULL, 5500000, '2026-12-01', 'Gaji bulanan'),
    (27, 'expense',  8,  1, NULL, 1200000, '2026-12-03', 'Sewa kos bulanan'),
    (28, 'expense',  5,  2, NULL, 225000,  '2026-12-12', 'Token listrik'),
    (29, 'expense',  9,  4, NULL, 350000,  '2026-12-20', 'Kado akhir tahun'),
    (30, 'expense',  2,  4, NULL, 38000,   '2026-12-28', 'Kopi susu gula aren'),
    (31, 'expense',  1,  7, NULL, 65000,   '2026-12-29', 'Makan siang ramen'),
    (32, 'expense',  3,  5, NULL, 42000,   '2026-12-30', 'Ojek online');

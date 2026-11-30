DROP INDEX IF EXISTS idx_orders_phone;
ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS orders_delivery_phone_check,
    DROP CONSTRAINT IF EXISTS orders_courier_address_check,
    DROP CONSTRAINT IF EXISTS orders_delivery_fee_check,
    DROP CONSTRAINT IF EXISTS orders_delivery_method_check,
    DROP COLUMN IF EXISTS delivery_fee_tiyn,
    DROP COLUMN IF EXISTS delivery_comment,
    DROP COLUMN IF EXISTS address,
    DROP COLUMN IF EXISTS city,
    DROP COLUMN IF EXISTS phone,
    DROP COLUMN IF EXISTS recipient_name,
    DROP COLUMN IF EXISTS delivery_method;

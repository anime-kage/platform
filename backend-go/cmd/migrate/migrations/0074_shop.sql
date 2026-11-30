-- What each member bought in the arcade shop with gold.
--
-- One row per member and item: shop items are owned, not consumed, so a second
-- purchase of the same item is refused by the key rather than by a check that
-- two quick clicks could both pass. The price is the price paid, kept because
-- the catalogue's price can change later.
CREATE TABLE IF NOT EXISTS game_purchases (
  user_id   integer     NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  item      text        NOT NULL,
  price     integer     NOT NULL CHECK (price >= 0),
  bought_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, item)
);

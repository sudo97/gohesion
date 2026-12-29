module Invoice (Invoice (..), LineItem (..)) where

data LineItem = LineItem
  { price :: Double
  }

data Invoice = Invoice
  { lineItems :: [LineItem]
  , paidAt :: Maybe Int
  , number :: Int
  , issuedAt :: Int
  , termDays :: Int
  }

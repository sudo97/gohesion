-- Invoice.hs
module Invoice where
data Invoice = Invoice { lineItems :: [Int], paidAt :: Maybe Int, number :: Int, issuedAt :: Int, termDays :: Int }

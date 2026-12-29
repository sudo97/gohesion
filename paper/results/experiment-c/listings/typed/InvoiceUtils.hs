module InvoiceUtils where

import Invoice (Invoice (..), LineItem (..))

invoiceTotal :: Invoice -> Double
invoiceTotal invoice = sum (map linePrice (lineItems invoice))
  where
    linePrice :: LineItem -> Double
    linePrice = price

isPaid :: Invoice -> Bool
isPaid invoice = paidAt invoice /= Nothing

invoiceLabel :: Invoice -> String
invoiceLabel invoice = "INV-" ++ show (number invoice)

dueDate :: Invoice -> Int
dueDate invoice = issuedAt invoice + termDays invoice

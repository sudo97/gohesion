-- InvoiceUtils.hs
module InvoiceUtils where
import Invoice (Invoice (..))
invoiceTotal :: Invoice -> Int
invoiceTotal invoice = sum (lineItems invoice)
isPaid :: Invoice -> Bool
isPaid invoice = paidAt invoice /= Nothing
formatInvoice :: Invoice -> String
formatInvoice invoice = "#" ++ show (number invoice)
dueDate :: Invoice -> Int
dueDate invoice = issuedAt invoice + termDays invoice

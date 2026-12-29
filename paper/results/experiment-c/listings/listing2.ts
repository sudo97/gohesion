const TAX_RATE = 0.25;

function addTax(net: number) {
  return net * (1 + TAX_RATE);
}

function formatPrice(net: number) {
  return `${addTax(net).toFixed(2)} EUR`;
}

const FREE_LIMIT = 100;

function shippingCost(net: number) {
  return addTax(net) >= FREE_LIMIT ? 0 : 10;
}

function describeShipping(net: number) {
  return shippingCost(net) === 0 ? "Free shipping" : "Standard shipping";
}

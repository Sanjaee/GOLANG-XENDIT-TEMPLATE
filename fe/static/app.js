(function () {
  const cart = [];
  const grid = document.getElementById('productGrid');
  const cartBar = document.getElementById('cartBar');
  const cartSummary = document.getElementById('cartSummary');
  const goCheckout = document.getElementById('goCheckout');

  function updateCartBar() {
    if (cart.length === 0) {
      cartBar.style.display = 'none';
      return;
    }
    const total = cart.reduce(function (sum, i) { return sum + i.price * (i.qty || 1); }, 0);
    const count = cart.reduce(function (sum, i) { return sum + (i.qty || 1); }, 0);
    cartSummary.textContent = count + ' item - Rp ' + total.toLocaleString('id-ID');
    cartBar.style.display = 'flex';
    goCheckout.href = '/checkout?amount=' + Math.round(total) + '&items=' + encodeURIComponent(JSON.stringify(cart));
  }

  if (grid) {
    grid.addEventListener('click', function (e) {
      const card = e.target.closest('.product-card');
      if (!card || !e.target.classList.contains('add-cart')) return;
      const id = card.dataset.id;
      const price = parseFloat(card.dataset.price);
      const name = card.dataset.name;
      const existing = cart.find(function (i) { return String(i.id) === id; });
      if (existing) existing.qty = (existing.qty || 1) + 1;
      else cart.push({ id, price, name, qty: 1 });
      updateCartBar();
    });
  }

  var params = new URLSearchParams(window.location.search);
  var amount = params.get('amount');
  if (amount && document.getElementById('requestAmount')) {
    document.getElementById('requestAmount').value = amount;
  }
})();

(function () {
  var params = new URLSearchParams(window.location.search);
  if (params.get('amount')) {
    var el = document.getElementById('requestAmount');
    if (el) el.value = params.get('amount');
  }
  document.getElementById('referenceId').value = 'order_' + Date.now();

  var methods = [];
  var selected = null;

  fetch('/api/payment-methods')
    .then(function (r) { return r.json(); })
    .then(function (list) {
      methods = list;
      var container = document.getElementById('paymentMethodsList');
      list.forEach(function (m, i) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'payment-method';
        btn.dataset.index = i;
        btn.innerHTML = '<strong>' + (m.label || m.channel_code) + '</strong><span>' + m.type + ' / ' + m.channel_code + ' (' + m.country + ' ' + m.currency + ')</span>';
        btn.addEventListener('click', function () {
          document.querySelectorAll('.payment-method').forEach(function (b) { b.classList.remove('selected'); });
          btn.classList.add('selected');
          selected = m;
          showExtraFields(m);
        });
        container.appendChild(btn);
      });
    });

  function showExtraFields(m) {
    var extra = document.getElementById('extraFields');
    var cardFields = document.getElementById('cardFields');
    var customerFields = document.getElementById('customerFields');
    var tokenField = document.getElementById('tokenField');
    var reusableFields = document.getElementById('reusableFields');
    cardFields.style.display = 'none';
    customerFields.style.display = 'none';
    tokenField.style.display = 'none';
    reusableFields.style.display = 'none';
    if (m.needs_card) {
      extra.style.display = 'block';
      cardFields.style.display = 'block';
      document.getElementById('skipThreeDS').checked = !!m.skip_three_ds;
      document.getElementById('manualCapture').checked = m.capture_method === 'MANUAL';
    }
    if (m.needs_customer) {
      extra.style.display = 'block';
      customerFields.style.display = 'block';
    } else if (m.needs_token) {
      extra.style.display = 'block';
      tokenField.style.display = 'block';
    } else if (m.type === 'REUSABLE_PAYMENT_CODE') {
      extra.style.display = 'block';
      reusableFields.style.display = 'block';
    } else {
      extra.style.display = 'none';
    }
  }

  document.getElementById('btnCreatePayment').addEventListener('click', function () {
    if (!selected) {
      alert('Pilih metode pembayaran dulu.');
      return;
    }
    var payload = {
      reference_id: document.getElementById('referenceId').value.trim(),
      type: selected.type,
      channel_code: selected.channel_code,
      country: selected.country,
      currency: selected.currency,
      request_amount: parseFloat(document.getElementById('requestAmount').value) || 100000,
      description: document.getElementById('description').value.trim() || 'Payment'
    };
    if (selected.capture_method) payload.capture_method = selected.capture_method;
    if (selected.needs_card) {
      payload.channel_properties = {
        mid_label: 'CTV_TEST',
        card_details: {
          card_number: document.getElementById('cardNumber').value.trim() || '4000000000001091',
          expiry_month: document.getElementById('expiryMonth').value.trim() || '12',
          expiry_year: document.getElementById('expiryYear').value.trim() || '2025',
          cvn: document.getElementById('cvn').value.trim() || '123',
          cardholder_first_name: (document.getElementById('cardholderName').value || 'John').split(' ')[0],
          cardholder_last_name: (document.getElementById('cardholderName').value || 'John').split(' ').slice(1).join(' ') || 'Doe',
          cardholder_email: document.getElementById('cardholderEmail').value || 'john@example.com',
          cardholder_phone_number: document.getElementById('cardholderPhone').value || '+628123456789'
        },
        skip_three_ds: document.getElementById('skipThreeDS').checked,
        success_return_url: window.location.origin + '/payment/' + payload.reference_id + '?status=success',
        failure_return_url: window.location.origin + '/payment/' + payload.reference_id + '?status=failure'
      };
      if (payload.channel_properties.skip_three_ds === false) delete payload.channel_properties.skip_three_ds;
      if (document.getElementById('manualCapture').checked) payload.capture_method = 'MANUAL';
    }
    if (selected.needs_customer) {
      payload.customer = {
        type: 'INDIVIDUAL',
        reference_id: document.getElementById('custRefId').value || 'cust_' + Date.now(),
        individual_detail: {
          given_names: document.getElementById('givenNames').value || 'Juan',
          surname: document.getElementById('surname').value || 'Dela Cruz'
        },
        email: document.getElementById('custEmail').value || 'juan@example.com',
        mobile_number: document.getElementById('mobileNumber').value || '+639123456789'
      };
      payload.channel_properties = payload.channel_properties || {};
      payload.channel_properties.success_return_url = window.location.origin + '/payment/' + payload.reference_id + '?status=success';
      payload.channel_properties.failure_return_url = window.location.origin + '/payment/' + payload.reference_id + '?status=failure';
    }
    if (selected.needs_token) {
      payload.payment_token_id = document.getElementById('paymentTokenId').value.trim();
      if (!payload.payment_token_id) {
        alert('Isi Payment Token ID untuk Pay with Token.');
        return;
      }
      payload.channel_properties = { success_return_url: window.location.origin + '/payment/' + payload.reference_id, failure_return_url: window.location.origin + '/payment/' + payload.reference_id };
    }
    if (selected.type === 'REUSABLE_PAYMENT_CODE' && selected.channel_code === 'VIETCAPITAL_VIRTUAL_ACCOUNT') {
      payload.channel_properties = { display_name: document.getElementById('displayName').value || 'XenCommerce Shop' };
    }
    if (selected.channel_code === 'QRPROMPTPAY') {
      payload.channel_properties = payload.channel_properties || {};
      payload.channel_properties.qr_string_type = 'DYNAMIC';
    }

    fetch('/api/payment/create', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    })
      .then(function (r) { return r.json().then(function (data) { return { ok: r.ok, status: r.status, data: data }; }); })
      .then(function (res) {
        var resultEl = document.getElementById('result');
        resultEl.style.display = 'block';
        if (res.ok) {
          resultEl.className = 'result-box';
          var html = '<p><strong>Payment Request dibuat</strong></p><p>Status: ' + (res.data.status || '') + '</p>';
          if (res.data.checkout_url) {
            html += '<p><a href="' + res.data.checkout_url + '" class="btn btn-primary" target="_blank">Buka halaman pembayaran</a></p>';
          }
          html += '<p><a href="/payment/' + encodeURIComponent(payload.reference_id) + '">Lihat status (polling tiap 5 detik)</a></p>';
          resultEl.innerHTML = html;
        } else {
          resultEl.className = 'result-box error';
          resultEl.innerHTML = '<p>Error ' + res.status + '</p><pre>' + JSON.stringify(res.data, null, 2) + '</pre>';
        }
      })
      .catch(function (err) {
        document.getElementById('result').style.display = 'block';
        document.getElementById('result').className = 'result-box error';
        document.getElementById('result').innerHTML = '<p>Request gagal: ' + err.message + '</p>';
      });
  });
})();

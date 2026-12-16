-- +goose Up
-- Every tenant policy used to repeat the whole ownership chain: payments
-- joined invoices, subscriptions and customers, although each of those tables
-- already has a policy that does the same. PostgreSQL applies the policies of
-- the tables inside a policy as well, so the checks multiplied: one payment
-- history query expanded to hundreds of subqueries and took most of its time
-- to plan.
--
-- A policy now checks only its direct parent, and the parent's own policy
-- limits the parent to the same business. USING decides who owns a row. The
-- rules between rows (a subscription uses a plan of the same business, a
-- payment belongs to the same invoice as its charge) stay in WITH CHECK, which
-- PostgreSQL applies to every INSERT and UPDATE by a tenant, so reads no longer
-- repeat them. The chain ends at customers, services, coupons, users and
-- merchant_embed_sites, which compare business_id with the scope.
--
-- (SELECT paylanggan_business_scope()) IS NOT NULL keeps these policies closed for
-- roles without a business scope (platform, identity, resolver), which have
-- wider read policies on some parents. Their own policies are unchanged.

-- The scope is read through a scalar subquery, (SELECT paylanggan_business_scope()),
-- so PostgreSQL evaluates it once per query instead of once per row.

ALTER POLICY tenant_isolation ON plans USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM products pr WHERE pr.id = plans.product_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM products pr WHERE pr.id = plans.product_id)
);

ALTER POLICY tenant_isolation ON subscriptions USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM customers c WHERE c.id = subscriptions.customer_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM customers c WHERE c.id = subscriptions.customer_id)
    AND EXISTS (SELECT 1 FROM plans p WHERE p.id = subscriptions.plan_id)
);

ALTER POLICY tenant_isolation ON invoices USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = invoices.subscription_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = invoices.subscription_id)
);

ALTER POLICY tenant_isolation ON invoice_items USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = invoice_items.invoice_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = invoice_items.invoice_id)
);

ALTER POLICY tenant_isolation ON payments USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = payments.invoice_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = payments.invoice_id)
);

ALTER POLICY tenant_isolation ON payment_attempts USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = payment_attempts.invoice_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM payments p WHERE p.id = payment_attempts.payment_id AND p.invoice_id = payment_attempts.invoice_id)
);

ALTER POLICY tenant_isolation ON autopay_charges USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = autopay_charges.invoice_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM payments p WHERE p.id = autopay_charges.payment_id AND p.invoice_id = autopay_charges.invoice_id)
    AND EXISTS (SELECT 1 FROM payment_methods pm JOIN subscriptions s ON s.customer_id = pm.customer_id JOIN invoices i ON i.subscription_id = s.id
        WHERE pm.id = autopay_charges.payment_method_id AND i.id = autopay_charges.invoice_id)
);

ALTER POLICY tenant_isolation ON checkout_sessions USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
    AND EXISTS (SELECT 1 FROM invoices i WHERE i.id = checkout_sessions.invoice_id)
    AND (payment_id IS NULL OR EXISTS (SELECT 1 FROM payments p WHERE p.id = checkout_sessions.payment_id AND p.invoice_id = checkout_sessions.invoice_id))
);

ALTER POLICY tenant_isolation ON portal_checkout_access USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM checkout_sessions cs WHERE cs.id = portal_checkout_access.checkout_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM checkout_sessions cs WHERE cs.id = portal_checkout_access.checkout_id)
);

ALTER POLICY tenant_isolation ON subscription_add_ons USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = subscription_add_ons.subscription_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = subscription_add_ons.subscription_id)
    AND EXISTS (SELECT 1 FROM add_ons a WHERE a.id = subscription_add_ons.add_on_id)
);

ALTER POLICY tenant_isolation ON subscription_coupons USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = subscription_coupons.subscription_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = subscription_coupons.subscription_id)
    AND EXISTS (SELECT 1 FROM coupons cp WHERE cp.id = subscription_coupons.coupon_id)
);

ALTER POLICY tenant_isolation ON subscription_autopay USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = subscription_autopay.subscription_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM payment_methods pm JOIN subscriptions s ON s.customer_id = pm.customer_id
        WHERE pm.id = subscription_autopay.payment_method_id AND s.id = subscription_autopay.subscription_id)
    AND (updated_by IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = subscription_autopay.updated_by))
);

ALTER POLICY tenant_isolation ON trial_card_sessions USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = trial_card_sessions.subscription_id)
);

ALTER POLICY tenant_isolation ON email_deliveries USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
    AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.id = email_deliveries.subscription_id)
    AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i WHERE i.id = email_deliveries.invoice_id AND i.subscription_id = email_deliveries.subscription_id))
);

ALTER POLICY tenant_isolation ON merchant_orders USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND business_id = (SELECT paylanggan_business_scope())
    AND EXISTS (SELECT 1 FROM plans p WHERE p.id = merchant_orders.plan_id)
    AND (invoice_id IS NULL OR EXISTS (SELECT 1 FROM invoices i WHERE i.id = merchant_orders.invoice_id))
);

ALTER POLICY tenant_isolation ON merchant_embed_site_plans USING (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM merchant_embed_sites site WHERE site.id = merchant_embed_site_plans.site_id)
) WITH CHECK (
    (SELECT paylanggan_business_scope()) IS NOT NULL
    AND EXISTS (SELECT 1 FROM merchant_embed_sites site WHERE site.id = merchant_embed_site_plans.site_id)
    AND EXISTS (SELECT 1 FROM plans p WHERE p.id = merchant_embed_site_plans.plan_id)
);

-- The remaining policies keep their rules and only read the scope once.
ALTER POLICY tenant_isolation ON add_ons USING ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = add_ons.service_id) AND (sv.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = add_ons.service_id) AND (sv.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON audit_logs USING (((business_id = (SELECT paylanggan_business_scope())) AND ((user_id IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = audit_logs.user_id) AND (u.business_id = (SELECT paylanggan_business_scope())))))))) WITH CHECK (((business_id = (SELECT paylanggan_business_scope())) AND ((user_id IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = audit_logs.user_id) AND (u.business_id = (SELECT paylanggan_business_scope()))))))));
ALTER POLICY tenant_isolation ON business_payment_gateways USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON business_webhook_logs USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON businesses USING ((id = (SELECT paylanggan_business_scope()))) WITH CHECK ((id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON coupons USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON customer_portal_requests USING ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_requests.site_id) AND (site.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_requests.site_id) AND (site.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON customer_portal_sessions USING ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_sessions.site_id) AND (site.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_sessions.site_id) AND (site.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON customers USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON merchant_api_keys USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON merchant_embed_sites USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON password_reset_requests USING ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = password_reset_requests.user_id) AND (u.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = password_reset_requests.user_id) AND (u.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON payment_methods USING ((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = payment_methods.customer_id) AND (c.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = payment_methods.customer_id) AND (c.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON platform_autopay_charges USING ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_autopay_charges.invoice_id) AND (i.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_autopay_charges.invoice_id) AND (i.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON platform_checkout_sessions USING ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_checkout_sessions.invoice_id) AND (i.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_checkout_sessions.invoice_id) AND (i.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON platform_email_deliveries USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON platform_invoices USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON platform_subscriptions USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON pricing_approvals USING (((business_id = (SELECT paylanggan_business_scope())) AND ((requested_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.requested_by) AND (u.business_id = (SELECT paylanggan_business_scope())))))) AND ((decided_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.decided_by) AND (u.business_id = (SELECT paylanggan_business_scope())))))))) WITH CHECK (((business_id = (SELECT paylanggan_business_scope())) AND ((requested_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.requested_by) AND (u.business_id = (SELECT paylanggan_business_scope())))))) AND ((decided_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.decided_by) AND (u.business_id = (SELECT paylanggan_business_scope()))))))));
ALTER POLICY tenant_isolation ON product_add_ons USING ((EXISTS ( SELECT 1
   FROM ((products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
     JOIN add_ons a ON ((a.service_id = sv.id)))
  WHERE ((pr.id = product_add_ons.product_id) AND (a.id = product_add_ons.add_on_id) AND (sv.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM ((products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
     JOIN add_ons a ON ((a.service_id = sv.id)))
  WHERE ((pr.id = product_add_ons.product_id) AND (a.id = product_add_ons.add_on_id) AND (sv.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON products USING ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = products.service_id) AND (sv.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = products.service_id) AND (sv.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON services USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON trial_card_authorizations USING (((business_id = (SELECT paylanggan_business_scope())) AND (EXISTS ( SELECT 1
   FROM trial_card_sessions t
  WHERE ((t.id = trial_card_authorizations.trial_card_session_id) AND (t.business_id = (SELECT paylanggan_business_scope()))))))) WITH CHECK (((business_id = (SELECT paylanggan_business_scope())) AND (EXISTS ( SELECT 1
   FROM trial_card_sessions t
  WHERE ((t.id = trial_card_authorizations.trial_card_session_id) AND (t.business_id = (SELECT paylanggan_business_scope())))))));
ALTER POLICY tenant_isolation ON user_sessions USING ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = user_sessions.user_id) AND (u.business_id = (SELECT paylanggan_business_scope())))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = user_sessions.user_id) AND (u.business_id = (SELECT paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON users USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));
ALTER POLICY tenant_isolation ON webhook_events USING ((business_id = (SELECT paylanggan_business_scope()))) WITH CHECK ((business_id = (SELECT paylanggan_business_scope())));

-- +goose Down
ALTER POLICY tenant_isolation ON add_ons USING ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = add_ons.service_id) AND (sv.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = add_ons.service_id) AND (sv.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON audit_logs USING (((business_id = paylanggan_business_scope()) AND ((user_id IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = audit_logs.user_id) AND (u.business_id = paylanggan_business_scope()))))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND ((user_id IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = audit_logs.user_id) AND (u.business_id = paylanggan_business_scope())))))));
ALTER POLICY tenant_isolation ON autopay_charges USING (((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = autopay_charges.invoice_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = autopay_charges.payment_id) AND (p.invoice_id = autopay_charges.invoice_id)))) AND (EXISTS ( SELECT 1
   FROM ((payment_methods pm
     JOIN subscriptions s ON ((s.customer_id = pm.customer_id)))
     JOIN invoices i ON ((i.subscription_id = s.id)))
  WHERE ((pm.id = autopay_charges.payment_method_id) AND (i.id = autopay_charges.invoice_id)))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = autopay_charges.invoice_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = autopay_charges.payment_id) AND (p.invoice_id = autopay_charges.invoice_id)))) AND (EXISTS ( SELECT 1
   FROM ((payment_methods pm
     JOIN subscriptions s ON ((s.customer_id = pm.customer_id)))
     JOIN invoices i ON ((i.subscription_id = s.id)))
  WHERE ((pm.id = autopay_charges.payment_method_id) AND (i.id = autopay_charges.invoice_id))))));
ALTER POLICY tenant_isolation ON business_payment_gateways USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON business_webhook_logs USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON businesses USING ((id = paylanggan_business_scope())) WITH CHECK ((id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON checkout_sessions USING (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = checkout_sessions.invoice_id) AND (c.business_id = paylanggan_business_scope())))) AND ((payment_id IS NULL) OR (EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = checkout_sessions.payment_id) AND (p.invoice_id = checkout_sessions.invoice_id))))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = checkout_sessions.invoice_id) AND (c.business_id = paylanggan_business_scope())))) AND ((payment_id IS NULL) OR (EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = checkout_sessions.payment_id) AND (p.invoice_id = checkout_sessions.invoice_id)))))));
ALTER POLICY tenant_isolation ON coupons USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON customer_portal_requests USING ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_requests.site_id) AND (site.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_requests.site_id) AND (site.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON customer_portal_sessions USING ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_sessions.site_id) AND (site.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = customer_portal_sessions.site_id) AND (site.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON customers USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON email_deliveries USING (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = email_deliveries.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND ((invoice_id IS NULL) OR (EXISTS ( SELECT 1
   FROM invoices i
  WHERE ((i.id = email_deliveries.invoice_id) AND (i.subscription_id = email_deliveries.subscription_id))))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = email_deliveries.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND ((invoice_id IS NULL) OR (EXISTS ( SELECT 1
   FROM invoices i
  WHERE ((i.id = email_deliveries.invoice_id) AND (i.subscription_id = email_deliveries.subscription_id)))))));
ALTER POLICY tenant_isolation ON invoice_items USING ((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = invoice_items.invoice_id) AND (c.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = invoice_items.invoice_id) AND (c.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON invoices USING ((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = invoices.subscription_id) AND (c.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = invoices.subscription_id) AND (c.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON merchant_api_keys USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON merchant_embed_site_plans USING (((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = merchant_embed_site_plans.site_id) AND (site.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = merchant_embed_site_plans.plan_id) AND (sv.business_id = paylanggan_business_scope())))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM merchant_embed_sites site
  WHERE ((site.id = merchant_embed_site_plans.site_id) AND (site.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = merchant_embed_site_plans.plan_id) AND (sv.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON merchant_embed_sites USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON merchant_orders USING (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = merchant_orders.plan_id) AND (sv.business_id = paylanggan_business_scope())))) AND ((invoice_id IS NULL) OR (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = merchant_orders.invoice_id) AND (c.business_id = paylanggan_business_scope()))))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = merchant_orders.plan_id) AND (sv.business_id = paylanggan_business_scope())))) AND ((invoice_id IS NULL) OR (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = merchant_orders.invoice_id) AND (c.business_id = paylanggan_business_scope())))))));
ALTER POLICY tenant_isolation ON password_reset_requests USING ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = password_reset_requests.user_id) AND (u.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = password_reset_requests.user_id) AND (u.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON payment_attempts USING (((EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = payment_attempts.payment_id) AND (p.invoice_id = payment_attempts.invoice_id)))) AND (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = payment_attempts.invoice_id) AND (c.business_id = paylanggan_business_scope())))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM payments p
  WHERE ((p.id = payment_attempts.payment_id) AND (p.invoice_id = payment_attempts.invoice_id)))) AND (EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = payment_attempts.invoice_id) AND (c.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON payment_methods USING ((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = payment_methods.customer_id) AND (c.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = payment_methods.customer_id) AND (c.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON payments USING ((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = payments.invoice_id) AND (c.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM ((invoices i
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((i.id = payments.invoice_id) AND (c.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON plans USING ((EXISTS ( SELECT 1
   FROM (products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((pr.id = plans.product_id) AND (sv.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM (products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((pr.id = plans.product_id) AND (sv.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON platform_autopay_charges USING ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_autopay_charges.invoice_id) AND (i.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_autopay_charges.invoice_id) AND (i.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON platform_checkout_sessions USING ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_checkout_sessions.invoice_id) AND (i.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM platform_invoices i
  WHERE ((i.id = platform_checkout_sessions.invoice_id) AND (i.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON platform_email_deliveries USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON platform_invoices USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON platform_subscriptions USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON portal_checkout_access USING ((EXISTS ( SELECT 1
   FROM (((checkout_sessions cs
     JOIN invoices i ON ((i.id = cs.invoice_id)))
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((cs.id = portal_checkout_access.checkout_id) AND (c.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM (((checkout_sessions cs
     JOIN invoices i ON ((i.id = cs.invoice_id)))
     JOIN subscriptions s ON ((s.id = i.subscription_id)))
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((cs.id = portal_checkout_access.checkout_id) AND (c.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON pricing_approvals USING (((business_id = paylanggan_business_scope()) AND ((requested_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.requested_by) AND (u.business_id = paylanggan_business_scope()))))) AND ((decided_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.decided_by) AND (u.business_id = paylanggan_business_scope()))))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND ((requested_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.requested_by) AND (u.business_id = paylanggan_business_scope()))))) AND ((decided_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = pricing_approvals.decided_by) AND (u.business_id = paylanggan_business_scope())))))));
ALTER POLICY tenant_isolation ON product_add_ons USING ((EXISTS ( SELECT 1
   FROM ((products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
     JOIN add_ons a ON ((a.service_id = sv.id)))
  WHERE ((pr.id = product_add_ons.product_id) AND (a.id = product_add_ons.add_on_id) AND (sv.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM ((products pr
     JOIN services sv ON ((sv.id = pr.service_id)))
     JOIN add_ons a ON ((a.service_id = sv.id)))
  WHERE ((pr.id = product_add_ons.product_id) AND (a.id = product_add_ons.add_on_id) AND (sv.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON products USING ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = products.service_id) AND (sv.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM services sv
  WHERE ((sv.id = products.service_id) AND (sv.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON services USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON subscription_add_ons USING (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_add_ons.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM (add_ons a
     JOIN services sv ON ((sv.id = a.service_id)))
  WHERE ((a.id = subscription_add_ons.add_on_id) AND (sv.business_id = paylanggan_business_scope())))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_add_ons.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM (add_ons a
     JOIN services sv ON ((sv.id = a.service_id)))
  WHERE ((a.id = subscription_add_ons.add_on_id) AND (sv.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON subscription_autopay USING (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_autopay.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((payment_methods pm
     JOIN customers c ON ((c.id = pm.customer_id)))
     JOIN subscriptions s ON ((s.customer_id = c.id)))
  WHERE ((pm.id = subscription_autopay.payment_method_id) AND (s.id = subscription_autopay.subscription_id)))) AND ((updated_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = subscription_autopay.updated_by) AND (u.business_id = paylanggan_business_scope()))))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_autopay.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((payment_methods pm
     JOIN customers c ON ((c.id = pm.customer_id)))
     JOIN subscriptions s ON ((s.customer_id = c.id)))
  WHERE ((pm.id = subscription_autopay.payment_method_id) AND (s.id = subscription_autopay.subscription_id)))) AND ((updated_by IS NULL) OR (EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = subscription_autopay.updated_by) AND (u.business_id = paylanggan_business_scope())))))));
ALTER POLICY tenant_isolation ON subscription_coupons USING (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_coupons.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM coupons cp
  WHERE ((cp.id = subscription_coupons.coupon_id) AND (cp.business_id = paylanggan_business_scope())))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = subscription_coupons.subscription_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM coupons cp
  WHERE ((cp.id = subscription_coupons.coupon_id) AND (cp.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON subscriptions USING (((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = subscriptions.customer_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = subscriptions.plan_id) AND (sv.business_id = paylanggan_business_scope())))))) WITH CHECK (((EXISTS ( SELECT 1
   FROM customers c
  WHERE ((c.id = subscriptions.customer_id) AND (c.business_id = paylanggan_business_scope())))) AND (EXISTS ( SELECT 1
   FROM ((plans p
     JOIN products pr ON ((pr.id = p.product_id)))
     JOIN services sv ON ((sv.id = pr.service_id)))
  WHERE ((p.id = subscriptions.plan_id) AND (sv.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON trial_card_authorizations USING (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM trial_card_sessions t
  WHERE ((t.id = trial_card_authorizations.trial_card_session_id) AND (t.business_id = paylanggan_business_scope())))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM trial_card_sessions t
  WHERE ((t.id = trial_card_authorizations.trial_card_session_id) AND (t.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON trial_card_sessions USING (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = trial_card_sessions.subscription_id) AND (c.business_id = paylanggan_business_scope())))))) WITH CHECK (((business_id = paylanggan_business_scope()) AND (EXISTS ( SELECT 1
   FROM (subscriptions s
     JOIN customers c ON ((c.id = s.customer_id)))
  WHERE ((s.id = trial_card_sessions.subscription_id) AND (c.business_id = paylanggan_business_scope()))))));
ALTER POLICY tenant_isolation ON user_sessions USING ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = user_sessions.user_id) AND (u.business_id = paylanggan_business_scope()))))) WITH CHECK ((EXISTS ( SELECT 1
   FROM users u
  WHERE ((u.id = user_sessions.user_id) AND (u.business_id = paylanggan_business_scope())))));
ALTER POLICY tenant_isolation ON users USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));
ALTER POLICY tenant_isolation ON webhook_events USING ((business_id = paylanggan_business_scope())) WITH CHECK ((business_id = paylanggan_business_scope()));

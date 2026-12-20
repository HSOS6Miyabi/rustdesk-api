# Typed RustDesk audit storage

PostgreSQL stores connection audit action as smallint (0 legacy empty, 1 new, 2 close). Go JSON, externally visible sort order and CSV filter labels are unchanged. Login-log host addresses use inet (host masks only). A nullable display override retains legacy empty, differently spelled, or opaque values without copying normal addresses. Null remains null for database sort semantics and remains an empty display value where the old API used an empty display value. Client-protocol IP fields elsewhere are unchanged.

The startup migration is transactional with the schema checkpoint. Stop old-version writers before promotion. It refuses unknown historical action values or live conversions over 100,000 rows per table; do not delete records to bypass this gate. Profile the dataset and arrange a reviewed DBA migration if the gate rejects it. Permission and native upgrade replay must pass before deployment.

The two readable views expose numeric codes/host values and display labels only to identities already authorized for the underlying base data. They use security-invoker semantics and are never granted to PUBLIC or in-app accounts. Ordinary users keep the existing application's row authorization checks.

The previous synthetic measurement of about 3.79% savings is representative only. No data-size claim is made for a real install.

# Separate development and Steam authentication providers

The local development server, client, and automated tests use a local development identity provider, while production Steam builds use Steam session-ticket authentication. Both providers resolve to the same internal account model; username/password authentication is out of scope for the Steam-only MVP. The offline showcase does not connect or authenticate at all.

The MVP has three explicit executable modes: a local DevAuth server, a client that selects a local or production server address, and the serverless presentation showcase. This keeps ordinary coding, production login, and artist visual iteration independent.

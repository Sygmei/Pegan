# Pegan administrator commands.
#
# Set PEGAN_URL to override the production endpoint and pass the admin token
# explicitly or provide it through PEGAN_ADMIN_TOKEN.
# PEGAN_TUNNEL_PORT can be set to use a local TCP tunnel while preserving TLS
# for pegan.obencorp.dev, for example 1443 with LightningBNB.

const default_url = "https://pegan.obencorp.dev"

def pegan-url [] {
    $env.PEGAN_URL? | default $default_url
}

def tunnel-port [] {
    $env.PEGAN_TUNNEL_PORT?
}

def tunnel-url [path: string] {
    $"https://pegan.obencorp.dev($path)"
}

def admin-token [provided?: string] {
    let token = if ($provided | is-not-empty) {
        $provided
    } else {
        $env.PEGAN_ADMIN_TOKEN?
    }
    if ($token | is-empty) {
        error make {msg: "Set PEGAN_ADMIN_TOKEN or pass the admin token to pegan admin create-user"}
    }
    $token
}

export def "pegan admin create-user" [admin_token?: string] {
    let token = (admin-token $admin_token)
    let response = if (tunnel-port | is-not-empty) {
        let port = (tunnel-port)
        let connect_to = $"pegan.obencorp.dev:443:127.0.0.1:" + $port
        (
            ^curl
            --fail-with-body
            --silent
            --show-error
            --connect-to ($connect_to)
            --header ($"Authorization: Bearer ($token)")
            --data-binary ""
            (tunnel-url "/admin/users")
            | from json
        )
    } else {
        (
            http post
            -H [Authorization $"Bearer ($token)"]
            ($"(pegan-url)/admin/users")
            ""
        )
    }
    $response.token
}

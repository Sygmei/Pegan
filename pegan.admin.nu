# Pegan administrator commands.
#
# Set PEGAN_URL to override the production endpoint and pass the admin token
# explicitly or provide it through PEGAN_ADMIN_TOKEN.

const default_url = "https://pegan.obencorp.dev"

def pegan-url [] {
    $env.PEGAN_URL? | default $default_url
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
    let response = (
        http post
        -H [Authorization $"Bearer ($token)"]
        ($"(pegan-url)/admin/users")
        ""
    )
    $response.token
}

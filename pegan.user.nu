# Pegan user commands.
#
# Set PEGAN_USER_TOKEN once for the user token returned by the admin module.
# PEGAN_URL can be set to use a different Pegan endpoint.

const default_url = "https://pegan.obencorp.dev"

def pegan-url [] {
    $env.PEGAN_URL? | default $default_url
}

def user-token [] {
    let token = $env.PEGAN_USER_TOKEN?
    if ($token | is-empty) {
        error make {msg: "Set PEGAN_USER_TOKEN before using Pegan user commands"}
    }
    $token
}

export def "pegan user copy" [text?: string] {
    let content = if ($text | is-empty) {
        clip paste
    } else {
        $text
    }
    let _response = (
        http post
        -t "text/plain; charset=utf-8"
        -H [Authorization $"Bearer (user-token)"]
        ($"(pegan-url)/copy")
        $content
    )
    null
}

export def "pegan user paste" [] {
    (
        http get
        -H [Authorization $"Bearer (user-token)"]
        ($"(pegan-url)/paste")
    )
}

export def "pegan user copy-auto" [] {
    pegan user copy (clip paste)
}

export def "pegan user paste-auto" [] {
    pegan user paste | clip copy
}

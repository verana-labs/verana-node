#!/bin/bash
# Adds the harness test keys to the veranad test keyring; keys already there are kept.
#   KEYRING_HOME  veranad home of the keyring (default: veranad's, ~/.verana)
#   BINARY        veranad binary (default veranad)

# Variables
BINARY="${BINARY:-veranad}"
KEYRING_BACKEND="test"
HOME_ARGS=()
[ -n "${KEYRING_HOME:-}" ] && HOME_ARGS=(--home "$KEYRING_HOME")

# Define seed phrases for different roles
SEED_PHRASE_COOLUSER="pink glory help gown abstract eight nice crazy forward ketchup skill cheese"
SEED_PHRASE_TRUST_REGISTRY_CONTROLLER="simple stuff order coach cliff advance ugly dial right forward boring rhythm comfort initial girl either universe genre pony sort own cycle hurt grit"
SEED_PHRASE_ISSUER_GRANTOR="peace load monkey fuel safe rally ship panic vapor script confirm acid size silent grit muscle olive scissors seat drift vital universe affair hero"
SEED_PHRASE_ISSUER="aim fold come benefit stuff file host joy doll grid credit garbage helmet frown rubber depart project dinosaur leisure relax equip sting flat grief"
SEED_PHRASE_VERIFIER="intact link bench vapor sense during carbon symptom grab drop ramp city life bomb ice lock mimic wine furnace often buzz muscle bird layer"
SEED_PHRASE_CREDENTIAL_HOLDER="noodle stamp flip knife pretty sail giraffe drama art addict unable curious daughter will motion team chunk seek stuff target rhythm post release piece"
SEED_PHRASE_COUNCIL_MEMBER1="answer effort virtual mother muffin stadium buddy air enact luggage burger slim couch brass sight merge legend aspect clown boss august wish unknown wasp"
SEED_PHRASE_COUNCIL_MEMBER2="kitchen enough rough enforce bamboo easily exchange bullet error phone please razor claim quarter bounce stereo execute path pool series invite lucky warfare next"

# add_key NAME MNEMONIC adds the key unless the keyring holds it.
add_key() {
    if $BINARY keys show "$1" --keyring-backend "$KEYRING_BACKEND" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} >/dev/null 2>&1; then
        echo "$1 is already in the keyring"
        return
    fi
    echo "$2" | $BINARY keys add "$1" --recover --keyring-backend "$KEYRING_BACKEND" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"} >/dev/null 2>&1 || echo "could not add $1"
}

echo "Adding accounts to keyring..."

# Faucet account (cooluser), a genesis account of the local chain
add_key cooluser "$SEED_PHRASE_COOLUSER"

# Accounts of the earlier journeys
add_key Trust_Registry_Controller "$SEED_PHRASE_TRUST_REGISTRY_CONTROLLER"
add_key Issuer_Grantor_Applicant "$SEED_PHRASE_ISSUER_GRANTOR"
add_key Issuer_Applicant "$SEED_PHRASE_ISSUER"
add_key Verifier_Applicant "$SEED_PHRASE_VERIFIER"
add_key Credential_Holder "$SEED_PHRASE_CREDENTIAL_HOLDER"

# Council members: each is the only member of a genesis council corporation
add_key council_member1 "$SEED_PHRASE_COUNCIL_MEMBER1"
add_key council_member2 "$SEED_PHRASE_COUNCIL_MEMBER2"

echo "All accounts have been added to the keyring!"
echo "You can now run the test harness journeys."

# List all accounts for verification
echo "Listed accounts:"
$BINARY keys list --keyring-backend "$KEYRING_BACKEND" ${HOME_ARGS[@]+"${HOME_ARGS[@]}"}

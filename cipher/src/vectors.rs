//! The test vectors of section 8 of the specification, and answers of the
//! reference implementation in Python for the cipher cut down to fewer
//! layers and for a megabyte of the whole one.

/// Key, nonce, the first 32 bytes of the keystream, the SHA-256 of its first
/// 4096 bytes, and the tag over its first 1000 bytes.
pub const VECTORS: [(&str, &str, &str, &str, &str); 3] = [
    (
        "00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000",
        "00000000000000000000000000000000",
        "e2bccd794e71580d10f2706b7a7225a525a1fad3388d70d44d60b2cd94e16802",
        "9e96d1e00fd97e393c7c3f96952a351b8fc926dc0d56008452dc2ebcfbf358c9",
        "3d0634275d1f1effb90ddb26a9c8e99ed5b84b5fedb5f21070afc0590ff4180e",
    ),
    (
        "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
        "ffffffffffffffffffffffffffffffff",
        "eab03e0a324314f7ebea56b47ab4edc066be40f6fd332f94a8c5ddc91c1c76d7",
        "7b3991c4b6f72bb4c2507b2d7fcf97703233a222bac80bdda8241531ce32c950",
        "ed692fc5ed5cee4eb211424f70ed4a49e7f295b00b069961c80edd3bd4fb6fa2",
    ),
    (
        // "capsule's own cipher, version two, with a key of sixty-four byte"
        "63617073756c652773206f776e206369706865722c2076657273696f6e2074776f2c20776974682061206b6579206f662073697874792d666f75722062797465",
        // "a nonce, 16 long"
        "61206e6f6e63652c203136206c6f6e67",
        "ea61f18ea9f61ef02787eb5d3b4d30c06f60ff7760eb0d7b392955ad5b0aacf1",
        "9aa10661a39052443d31fde7059f3e5daae7ba334691d3954ecccaa986f7129a",
        "8f8a7ae2e355517536b4fe548de31eb692b2f47ac195a23c63025db193749f5d",
    ),
];

/// Under the key 0x42 x 64 and the nonce 0x17 x 16: SHA-256 of the first 256
/// bytes of keystream with 1, 2, ... 12 layers.
pub const REDUCED: [&str; 12] = [
    "49f099c25c8432603b15f650aa7cb1d7ef38c25e6f7805a327e34697d6e69564",
    "533cd51e75f6f4098ffeeb37cddf1a9df2613cb77a5c16c0ad2cace4155591d6",
    "55626f4fc87df1f62dab101a795dc0468785931984862b8c27834dc05334c47d",
    "ab677826cf95332e30ad8a8f4c53d490b6a0aa713e8a92d6e3df9e845152c10e",
    "8bdba673d99e908f32d52d36bcda3ca7315fd662720948aad5d072be88ea4891",
    "f492a8919c05ddd145261036ed771847594a2bc7039e35afccbe54d98d703b94",
    "3b13baeb01e99db58d4a3e81ab3f117f18262c6df710c7223c8dbffd34833c63",
    "29a3ed87ffa9bdbbeaa4fd92b68214a5c028e869042a7ddef06e1762e743efd3",
    "5d96bffb09add24a003d588a2e85a16e29fd4a764d5109490d0ff90ad81b1a72",
    "41db7e30798d1337faec903ef1dc54e496a01cb4fc1d0cf9ea5021241866e79b",
    "6b467e030db49e75731a440067899b8f8290335d7c03925ee8fd21bef6b97874",
    "703b29a98fc868c77c3b5ec6785fdc3abacd66b4a8de8c356a603929b0565f64",
];

/// Under the same key and nonce: SHA-256 of the first megabyte of keystream, and the tag over it.
pub const MEGABYTE: (&str, &str) = (
    "973e3793c9199866e93e75fec5bb98bf766ea82bf69768c40162c8634ae2ecd6",
    "b46e99257f79404e2abede2dd01a3e060c5ea594ad7322c9c3332017f6cdc1fa",
);

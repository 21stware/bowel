package com.oboo.bowel

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class NextModeTest {
    @Test
    fun cyclesThroughTheThreeModes() {
        assertEquals("global", BowelVpnService.nextMode("rule"))
        assertEquals("direct", BowelVpnService.nextMode("global"))
        assertEquals("rule", BowelVpnService.nextMode("direct"))
    }

    @Test
    fun noButtonForAModeItDoesNotKnow() {
        assertNull(BowelVpnService.nextMode(""))
        assertNull(BowelVpnService.nextMode("script"))
    }
}

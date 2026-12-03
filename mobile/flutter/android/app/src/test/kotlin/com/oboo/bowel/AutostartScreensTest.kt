package com.oboo.bowel

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AutostartScreensTest {
    @Test
    fun subBrandsShareTheirParentsScreens() {
        assertEquals(AutostartScreens.forVendor("Xiaomi"), AutostartScreens.forVendor("Redmi"))
        assertEquals(AutostartScreens.forVendor("Xiaomi"), AutostartScreens.forVendor("POCO"))
        assertEquals(AutostartScreens.forVendor("OPPO"), AutostartScreens.forVendor("OnePlus"))
        assertEquals(AutostartScreens.forVendor("OPPO"), AutostartScreens.forVendor("realme"))
        assertEquals(AutostartScreens.forVendor("vivo"), AutostartScreens.forVendor("iQOO"))
        assertEquals(AutostartScreens.forVendor("HUAWEI"), AutostartScreens.forVendor("HONOR"))
    }

    @Test
    fun eachKnownVendorHasItsOwnFirst() {
        assertEquals("com.miui.securitycenter", AutostartScreens.forVendor("Xiaomi").first().first)
        assertEquals("com.huawei.systemmanager", AutostartScreens.forVendor("HUAWEI").first().first)
        assertEquals("com.coloros.safecenter", AutostartScreens.forVendor("OnePlus").first().first)
        assertEquals("com.vivo.permissionmanager", AutostartScreens.forVendor("vivo").first().first)
        assertEquals("com.samsung.android.lool", AutostartScreens.forVendor("samsung").first().first)
        assertEquals("com.meizu.safe", AutostartScreens.forVendor("Meizu").first().first)
        // ColorOS has moved its screen between builds: every place is tried.
        assertEquals(4, AutostartScreens.forVendor("OPPO").size)
    }

    @Test
    fun otherPhonesHaveNone() {
        assertTrue(AutostartScreens.forVendor("Google").isEmpty())
        assertTrue(AutostartScreens.forVendor("").isEmpty())
        assertTrue(AutostartScreens.forVendor(" motorola ").isEmpty())
    }
}

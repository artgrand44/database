package org.art.db.common;

import java.util.Objects;

import com.github.davidmoten.geo.GeoHash;

public class Location implements Comparable<Location> {
	private String geoHash;
	
	public Location(double latitude, double longitude) {
		this.geoHash = GeoHash.encodeHash(latitude, longitude);
	}

	public Location(String geoHash) {
		this.geoHash = geoHash;
	}
	
	public boolean startsWith(Location other) {
		return this.geoHash.startsWith(other.geoHash);
	}
	
	public String getGeoHash() {
		return geoHash;
	}

	public void setGeoHash(String geoHash) {
		this.geoHash = geoHash;
	}

	@Override
	public int compareTo(Location that) {
		return this.geoHash.compareTo(that.geoHash);
	}

	@Override
	public int hashCode() {
		return Objects.hash(geoHash);
	}

	@Override
	public boolean equals(Object obj) {
		return obj instanceof Location other ? this.geoHash.equals(other.geoHash) : false;
	}

	@Override
	public String toString() {
		return "Location [geoHash=" + geoHash + "]";
	}
	
	
}
